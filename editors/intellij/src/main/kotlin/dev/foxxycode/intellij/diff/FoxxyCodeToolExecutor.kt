package dev.foxxycode.intellij.diff

import com.google.gson.JsonObject
import com.google.gson.JsonParser
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.command.WriteCommandAction
import com.intellij.openapi.diagnostic.logger
import com.intellij.openapi.editor.Document
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.project.Project
import com.intellij.openapi.vfs.LocalFileSystem
import com.intellij.openapi.vfs.VfsUtil
import com.intellij.openapi.vfs.VirtualFile
import dev.foxxycode.intellij.FoxxyCodeBundle
import dev.foxxycode.intellij.process.FoxxyCodeProcessManager
import dev.foxxycode.intellij.settings.FoxxyCodeSettings
import dev.foxxycode.intellij.terminal.FoxxyCodeTerminalCommandRunner
import dev.foxxycode.intellij.terminal.TerminalCommandTiming
import java.net.HttpURLConnection
import java.net.URI
import java.nio.charset.StandardCharsets
import java.nio.file.Path
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/**
 * What a delegated filesystem write needs, given the editor's current view of the file.
 * Pure decision logic so it is unit-testable without the platform.
 */
object ToolExecPlan {
    enum class Action {
        /** Replace the document text with `after` and save (the document was clean and matched `before`). */
        APPLY,

        /** Create the file with `after` as its content (`before` is empty and the file does not exist). */
        CREATE,

        /** The editor's buffer no longer matches what the agent read - answer with an error so it re-reads. */
        CONFLICT,

        /** This client cannot execute the call - the agent runs it locally. */
        NOT_HANDLED,
    }

    data class Decision(val action: Action, val message: String = "")

    /**
     * Line endings are not content: the agent's edit transforms treat LF, CRLF
     * and CR as equivalent (internal/tools/fs/edit.go), and an IDE save can
     * rewrite a document's endings to the project's separator policy without
     * touching its text. Compare through that same equivalence.
     */
    fun normalizeEol(s: String): String = s.replace("\r\n", "\n").replace("\r", "\n")

    /**
     * A BOM is not content either: the agent's preview carries the raw file
     * bytes (`before` keeps the BOM), while an IDE document stores the decoded
     * text and the platform re-applies the BOM on save. Strip it on both sides
     * of every comparison and before text goes into a document, or a BOM file
     * would report a conflict on every delegated edit.
     */
    fun stripBom(s: String): String = if (s.startsWith('\uFEFF')) s.substring(1) else s

    fun canRestore(writtenStamp: Long?, expected: String, currentStamp: Long, current: CharSequence): Boolean =
        writtenStamp != null && writtenStamp == currentStamp && expected.contentEquals(current)

    /**
     * @param currentText the document text, or null when the file does not exist
     * @param documentDirty whether the user has unsaved changes in that document
     */
    fun decide(
        path: String,
        before: String,
        after: String,
        currentText: String?,
        documentDirty: Boolean,
    ): Decision {
        if (path.isBlank()) return Decision(Action.NOT_HANDLED)
        if (currentText == null) {
            return if (before.isEmpty()) {
                Decision(Action.CREATE)
            } else {
                Decision(Action.CONFLICT, "file changed on disk since it was read; re-read and retry")
            }
        }
        if (documentDirty) {
            return Decision(Action.CONFLICT, "unsaved changes in the editor; save or revert them and retry")
        }
        if (normalizeEol(stripBom(currentText)) != normalizeEol(stripBom(before))) {
            return Decision(Action.CONFLICT, "file changed in the editor since it was read; re-read and retry")
        }
        return Decision(Action.APPLY)
    }
}

/** Pure line slicing of a delegated read, matching the agent's read tool. */
object ReadSlice {

    /**
     * Mirrors the agent's sliceLines: 1-based offset, limit lines, trailing newline
     * kept. An offset past the end of the file throws the same message the agent's
     * own reader reports, so the model learns the file is shorter than it assumed
     * instead of reading an empty result as an empty file. With no window asked
     * for (offset <= 1 and no limit) the text comes back untouched, an empty file
     * included - exactly as the agent's read returns it.
     */
    fun apply(content: String, offset: Int, limit: Int): String {
        val start = if (offset < 1) 1 else offset
        val windowEnd = if (limit > 0) start + limit - 1 else 0
        if (start <= 1 && windowEnd <= 0) return content
        val lines = content.split("\n").toMutableList()
        var hasTrailingNewline = false
        if (lines.isNotEmpty() && lines.last() == "") {
            lines.removeAt(lines.size - 1)
            hasTrailingNewline = true
        }
        if (start > lines.size) {
            throw IllegalArgumentException("offset $start is beyond end of file (${lines.size} lines)")
        }
        var end = if (limit > 0) start + limit - 1 else lines.size
        if (end < 1 || end > lines.size) end = lines.size
        val result = lines.subList(start - 1, end).joinToString("\n")
        return if (hasTrailingNewline && end == lines.size) result + "\n" else result
    }
}

object VfsArgs {
    // On Windows Go joins a drive-less rooted path to the workspace, while
    // Path.resolve starts at the drive root. Leave these and drive-relative
    // paths to the same native resolver that checked the permission.
    fun needsNativeWindowsPath(args: JsonObject): Boolean =
        listOf("path", "src", "dst", "cwd").any { key ->
            val path = args.get(key)?.takeIf { it.isJsonPrimitive }?.asString ?: return@any false
            path.startsWith('/') || path.startsWith('\\') ||
                (path.getOrNull(1) == ':' && path.getOrNull(2) != '/' && path.getOrNull(2) != '\\')
        }

    fun required(args: JsonObject, key: String, tool: String): String =
        args.get(key)?.takeIf { it.isJsonPrimitive && it.asJsonPrimitive.isString }?.asString?.takeIf { it.isNotBlank() }
            ?: throw IllegalArgumentException("$tool: $key is required")

    fun boolean(args: JsonObject, key: String, default: Boolean): Boolean {
        val value = args.get(key) ?: return default
        if (value.isJsonNull) return default
        require(value.isJsonPrimitive && value.asJsonPrimitive.isBoolean) { "$key must be a boolean" }
        return value.asBoolean
    }
}

/**
 * Executes delegated tool calls (`tool_execute` events on the IDE event stream) through the
 * editor's document model: `write` / `edit` / `apply_patch` land in the user's buffers and the
 * undo stack instead of the agent writing the file behind the editor. The answer travels back
 * as `POST /foxxycode/ide/tool-result`; until it arrives the agent writes nothing, and a
 * `not_handled` answer (setting off, non-file tool, disposed project) makes it run the call
 * locally. See docs/features/ide-tool-delegation.md for the contract.
 */
class FoxxyCodeToolExecutor(private val project: Project) {
    private val log = logger<FoxxyCodeToolExecutor>()

    private data class Outcome(val status: String, val output: String? = null, val error: String? = null)

    private fun handled(output: String) = Outcome("handled", output = output)
    private fun failed(error: String) = Outcome("handled", error = error)
    private fun notHandled() = Outcome("not_handled")

    private val hookStateLock = Object()
    private val hookResponders = HashMap<String, (Outcome) -> Unit>()
    private val expiredHookCalls = HashSet<String>()

    /**
     * The agent decodes workspace files through its own textenc (UTF-8 and legacy
     * charmaps); the IDE document decodes with the file's charset. When that charset
     * is not UTF-8 the two views of the same bytes diverge: the buffer would never
     * match `before`, and a save could rewrite the file in the wrong encoding. Such
     * a file stays with the agent's own tools, which decode and re-encode correctly.
     */
    private fun isUtf8Backed(vf: VirtualFile): Boolean =
        vf.charset.name().equals("UTF-8", ignoreCase = true)

    /** Thrown by [prepareHookPreview]; the call runs locally instead of failing. */
    private class EncodingNotSupported : IllegalStateException("file is not UTF-8; the agent edits it locally")

    /** Executes one Coddy ToolExecute payload and returns the hook's JSON answer. */
    fun executeHook(payload: JsonObject): JsonObject {
        // As with the native channel, a child's private turn stays in the agent.
        if (payload.has("subagent")) return JsonObject()
        val input = payload.getAsJsonObject("tool_input") ?: return JsonObject()
        val nonce = UUID.randomUUID().toString()
        val event = FoxxyCodeEditEvent(
            type = "tool_execute",
            toolCallId = payload.get("tool_use_id")?.asString.orEmpty(),
            sessionId = payload.get("session_id")?.asString.orEmpty(),
            path = "",
            before = "",
            after = "",
            tool = payload.get("tool_name")?.asString.orEmpty(),
            args = input.toString(),
            nonce = nonce,
            hook = true,
            cwd = payload.get("cwd")?.asString.orEmpty(),
            deadline = System.currentTimeMillis() + 55_000,
        )
        val done = CountDownLatch(1)
        var answer = JsonObject()
        synchronized(hookStateLock) {
            hookResponders[nonce] = { outcome ->
                answer = hookAnswer(outcome)
                done.countDown()
            }
        }
        execute(event)
        if (!done.await(55, TimeUnit.SECONDS)) {
            synchronized(hookStateLock) {
                if (hookResponders.remove(nonce) == null) {
                    return answer
                }
                expiredHookCalls.add(nonce)
            }
            return hookAnswer(failed("IDE execution timed out; inspect its effect before retrying"))
        }
        return answer
    }

    private fun hookAnswer(outcome: Outcome): JsonObject {
        if (outcome.status != "handled") return JsonObject()
        return JsonObject().apply {
            add("hookSpecificOutput", JsonObject().apply {
                addProperty("hookEventName", "ToolExecute")
                addProperty("handled", true)
                outcome.error?.let { addProperty("toolError", it) }
                    ?: addProperty("toolResult", outcome.output.orEmpty())
            })
        }
    }

    /** Runs on the SSE reader thread; the document work hops to the EDT. */
    fun execute(ev: FoxxyCodeEditEvent) {
        ApplicationManager.getApplication().invokeLater {
            if (ev.hook) {
                synchronized(hookStateLock) {
                    if (expiredHookCalls.remove(ev.nonce)) return@invokeLater
                }
            }
            if (project.isDisposed) {
                respond(ev, notHandled())
                return@invokeLater
            }
            // Past the agent's answer window its outcome is already unknown;
            // executing now could repeat work the model is told to inspect first.
            if (!ev.hook && ev.deadline > 0 && System.currentTimeMillis() >= ev.deadline) {
                log.debug("tool_execute expired for ${ev.toolCallId}; the agent already recorded an unknown outcome")
                respond(ev, notHandled())
                return@invokeLater
            }
            try {
                run(ev)
            } catch (e: EncodingNotSupported) {
                respond(ev, notHandled())
            } catch (e: Throwable) {
                // Throwable, not Exception: an AssertionError from the platform
                // (DocumentImpl rejects mixed line separators) must still answer
                // the agent, or the call waits out its timeout before falling back.
                log.warn("tool_execute failed", e)
                respond(ev, failed(e.message ?: "IDE execution failed"))
            }
        }
    }

    private fun run(input: FoxxyCodeEditEvent) {
        var ev = input
        val settings = FoxxyCodeSettings.getInstance().state
        if (!settings.ideToolExecution) {
            respond(ev, notHandled())
            return
        }
        // Native content edits already carry the backend's resolved path.
        if (com.intellij.openapi.util.SystemInfo.isWindows && ev.path.isBlank() &&
            parseArgs(ev)?.let(VfsArgs::needsNativeWindowsPath) == true
        ) {
            respond(ev, notHandled())
            return
        }
        // Per-tool switches: an off tool (or one this client does not own) runs
        // in the agent itself. plan_write falls through to the document path -
        // its event carries the path/before/after preview like a plain write.
        when (ev.tool) {
            "run_command" -> {
                if (ev.hook && settings.ideExecTerminal) runInTerminal(ev) else respond(ev, notHandled())
                return
            }
            "read" -> {
                if (settings.ideExecRead) readFromDocument(ev) else respond(ev, notHandled())
                return
            }
            "mkdir" -> {
                if (settings.ideExecMkdir) vfsOp(ev) else respond(ev, notHandled())
                return
            }
            "rm" -> {
                if (settings.ideExecRm) vfsOp(ev) else respond(ev, notHandled())
                return
            }
            "mv" -> {
                if (settings.ideExecMv) vfsOp(ev) else respond(ev, notHandled())
                return
            }
            "touch" -> {
                if (settings.ideExecTouch) vfsOp(ev) else respond(ev, notHandled())
                return
            }
            "plan_write" -> {
                if (!settings.ideExecPlanWrite) {
                    respond(ev, notHandled())
                    return
                }
            }
        }
        if (ev.hook && ev.tool in setOf("write", "edit", "apply_patch")) {
            try {
                ev = prepareHookPreview(ev)
            } catch (e: EncodingNotSupported) {
                // Preserve the outer not_handled route: the native tool owns
                // decoding and rewriting files in legacy encodings.
                throw e
            } catch (e: Throwable) {
                respond(ev, failed(e.message ?: "could not prepare the IDE edit"))
                return
            }
        }
        val path = ev.path
        // No file preview in the event: a non-fs tool, or an fs call whose
        // transform failed before the broadcast. This client executes nothing
        // here, so the agent must run the call itself. Check blankness without
        // trimming: leading and trailing spaces are valid Unix filename bytes.
        if (path.isBlank()) {
            respond(ev, notHandled())
            return
        }
        val vf = try {
            LocalFileSystem.getInstance().refreshAndFindFileByNioFile(Path.of(path))
        } catch (e: Exception) {
            log.debug("tool_execute rejected path $path: ${e.message}")
            null
        }
        if (vf == null || vf.isDirectory) {
            val d = ToolExecPlan.decide(path, ev.before, ev.after, null, false)
            when (d.action) {
                ToolExecPlan.Action.CREATE -> createFile(ev)
                else -> respond(ev, failed(d.message))
            }
            return
        }
        if (!isUtf8Backed(vf)) {
            log.debug("tool_execute declined $path: charset ${vf.charset.name()} is not UTF-8")
            respond(ev, notHandled())
            return
        }
        val doc = FileDocumentManager.getInstance().getDocument(vf)
        if (doc == null) {
            log.debug("tool_execute: no text document for $path (vf=${vf.path}, valid=${vf.isValid}, fileType=${vf.fileType.name})")
            respond(ev, notHandled())
            return
        }
        val stamp = doc.modificationStamp
        val original = doc.immutableCharSequence.toString()
        val dirty = FileDocumentManager.getInstance().isDocumentUnsaved(doc)
        val d = ToolExecPlan.decide(
            path, ev.before, ev.after,
            original,
            dirty,
        )
        when (d.action) {
            ToolExecPlan.Action.APPLY -> apply(ev, doc, stamp, original)
            ToolExecPlan.Action.CONFLICT -> respond(ev, failed(d.message))
            else -> respond(ev, notHandled())
        }
    }

    /** ToolExecute has no preview, so the IDE computes it from its own decoded document. */
    private fun prepareHookPreview(ev: FoxxyCodeEditEvent): FoxxyCodeEditEvent {
        val args = JsonParser.parseString(ev.args).asJsonObject
        val rawPath = args.get("path")?.takeIf { it.isJsonPrimitive }?.asString.orEmpty()
        if (rawPath.isBlank()) throw IllegalArgumentException("${ev.tool}: path is required")
        val path = resolveInProject(rawPath, ev.cwd)
        val vf = LocalFileSystem.getInstance().refreshAndFindFileByNioFile(path)
        if (vf != null && vf.isDirectory) throw IllegalArgumentException("${ev.tool}: $path is a directory")
        if (vf != null && !isUtf8Backed(vf)) throw EncodingNotSupported()
        val document = vf?.let { FileDocumentManager.getInstance().getDocument(it) }
        if (vf != null && document == null) throw EncodingNotSupported()
        val before = document?.immutableCharSequence?.toString().orEmpty()
        val after = HookEditTransform.apply(ev.tool, ev.args, before)
        return ev.copy(path = path.toString(), before = before, after = after)
    }

    /**
     * Foreground `run_command` runs in an IDE terminal (see
     * [dev.foxxycode.intellij.terminal.FoxxyCodeTerminalCommandRunner]); anything the
     * terminal cannot own - a background command, or one whose timeout outruns this
     * client's answer window - falls back to the agent's own runner.
     */
    private fun runInTerminal(ev: FoxxyCodeEditEvent) {
        val args = try {
            JsonParser.parseString(ev.args).asJsonObject
        } catch (e: Exception) {
            respond(ev, notHandled())
            return
        }
        val command = args.get("command")?.takeIf { it.isJsonPrimitive }?.asString.orEmpty()
        val background = args.get("background")?.takeIf { it.isJsonPrimitive }?.asBoolean ?: false
        val timeoutSeconds = args.get("timeout_seconds")?.takeIf { it.isJsonPrimitive }?.asInt ?: 0
        if (command.isBlank() || background) {
            respond(ev, notHandled())
            return
        }
        // The command must fit the agent's answer window along with the shell
        // startup and this answer's own travel: a terminal run that outlives the
        // window would race the agent's local fallback and run the command twice.
        val waitMs = TerminalCommandTiming.waitMs(
            timeoutSeconds, ev.hook, ev.deadline, System.currentTimeMillis(),
        ) ?: return respond(ev, notHandled())
        val workDir = TerminalWorkingDirectory.resolve(args, ev.cwd, project.basePath)
        ApplicationManager.getApplication().executeOnPooledThread {
            val r = try {
                FoxxyCodeTerminalCommandRunner.run(project, command, workDir, waitMs, ev.deadline)
            } catch (t: Throwable) {
                log.warn("run_command terminal failed", t)
                FoxxyCodeTerminalCommandRunner.Result(handled = false)
            }
            when {
                !r.handled -> respond(ev, notHandled())
                r.error.isNotEmpty() -> respond(ev, failed(r.error))
                else -> respond(ev, handled(r.output))
            }
        }
    }

    /**
     * `read` from the editor buffer: the document may hold unsaved changes the disk does
     * not. Directories, pictures and files no editor document backs are left to the
     * agent's own reader, which knows how to list and sniff them.
     */
    private fun readFromDocument(ev: FoxxyCodeEditEvent) {
        val args = parseArgs(ev) ?: return respond(ev, notHandled())
        val path = args.get("path")?.takeIf { it.isJsonPrimitive }?.asString.orEmpty()
        if (path.isBlank()) {
            respond(ev, notHandled())
            return
        }
        // The event carries no file preview for read, so the path is the tool's
        // own - relative ones resolve against the session cwd the event brings.
        val vf = try {
            LocalFileSystem.getInstance().refreshAndFindFileByNioFile(resolveInProject(path, ev.cwd))
        } catch (e: Exception) {
            null
        }
        val docVf = vf?.takeIf { it.isValid && !it.isDirectory }
        val doc = docVf?.let { FileDocumentManager.getInstance().getDocument(it) }
        if (docVf == null || doc == null) {
            respond(ev, notHandled())
            return
        }
        if (!isUtf8Backed(docVf)) {
            respond(ev, notHandled())
            return
        }
        val offset = args.get("offset")?.takeIf { it.isJsonPrimitive }?.asInt ?: 0
        val limit = args.get("limit")?.takeIf { it.isJsonPrimitive }?.asInt ?: 0
        val body = try {
            ReadSlice.apply(doc.immutableCharSequence.toString(), offset, limit)
        } catch (e: IllegalArgumentException) {
            // Same message the agent's own reader reports for a past-EOF offset.
            respond(ev, failed("read: " + (e.message ?: "read failed")))
            return
        }
        respond(ev, handled(body))
    }

    /**
     * mkdir / rm / mv / touch through the IDE's own filesystem: the project tree updates
     * at once and Local History keeps what the agent changed. The result strings mirror
     * the agent's tools.
     */
    private fun vfsOp(ev: FoxxyCodeEditEvent) {
        val args = parseArgs(ev) ?: return respond(ev, notHandled())
        if (ev.tool == "mv" && shouldDeclineMoveToNative(ev, args)) {
            respond(ev, notHandled())
            return
        }
        try {
            var outcome: String? = null
            var failure: String? = null
            WriteCommandAction.runWriteCommandAction(project, FoxxyCodeBundle.message("toolexec.command.vfs"), null, {
                try {
                    outcome = vfsOpLocked(ev, args)
                } catch (t: Throwable) {
                    failure = t.message ?: "filesystem operation failed"
                }
            })
            failure?.let { respond(ev, failed(it)) } ?: respond(ev, handled(outcome ?: ""))
        } catch (t: Throwable) {
            log.warn("vfs op failed", t)
            respond(ev, failed(t.message ?: "filesystem operation failed"))
        }
    }

    private fun shouldDeclineMoveToNative(ev: FoxxyCodeEditEvent, args: com.google.gson.JsonObject): Boolean {
        val srcText = VfsArgs.required(args, "src", ev.tool)
        val dstText = VfsArgs.required(args, "dst", ev.tool)
        val src = resolveInProject(srcText, ev.cwd)
        val dst = resolveInProject(dstText, ev.cwd)
        if (src == dst) return false
        val lfs = LocalFileSystem.getInstance()
        if (lfs.refreshAndFindFileByNioFile(dst) != null) return true
        if (src.parent != dst.parent && lfs.refreshAndFindFileByNioFile(dst.parent.resolve(src.fileName.toString())) != null) return true
        return false
    }

    private fun vfsOpLocked(ev: FoxxyCodeEditEvent, args: com.google.gson.JsonObject): String {
        val lfs = LocalFileSystem.getInstance()
        fun required(key: String) = VfsArgs.required(args, key, ev.tool)
        fun bool(key: String, default: Boolean = false) =
            VfsArgs.boolean(args, key, default)
        fun resolve(p: String) = resolveInProject(p, ev.cwd)
        return when (ev.tool) {
            "mkdir" -> {
                val target = resolve(required("path"))
                if (bool("parents", true)) {
                    VfsUtil.createDirectoryIfMissing(target.toString())
                        ?: throw IllegalStateException("mkdir: cannot create $target")
                } else {
                    if (lfs.refreshAndFindFileByNioFile(target) != null) {
                        throw IllegalStateException("mkdir: $target already exists")
                    }
                    val parent = lfs.refreshAndFindFileByNioFile(target.parent)
                        ?: throw IllegalStateException("mkdir: parent directory not found")
                    parent.createChildDirectory(this, target.fileName.toString())
                }
                "created directory $target"
            }
            "touch" -> {
                val target = resolve(required("path"))
                val createParents = bool("create_parents", true)
                val existing = lfs.refreshAndFindFileByNioFile(target)
                if (existing != null) {
                    val now = java.nio.file.attribute.FileTime.fromMillis(System.currentTimeMillis())
                    java.nio.file.Files.getFileAttributeView(
                        target,
                        java.nio.file.attribute.BasicFileAttributeView::class.java,
                    ).setTimes(now, now, null)
                    return "updated timestamps for $target"
                }
                if (createParents) {
                    VfsUtil.createDirectoryIfMissing(target.parent.toString())
                        ?: throw IllegalStateException("touch: cannot create ${target.parent}")
                }
                val parent = lfs.refreshAndFindFileByNioFile(target.parent)
                    ?: throw IllegalStateException("touch: parent directory not found")
                parent.createChildData(this, target.fileName.toString())
                "created file $target"
            }
            "rm" -> {
                val target = resolve(required("path"))
                val recursive = bool("recursive")
                val vf = lfs.refreshAndFindFileByNioFile(target)
                    ?: throw IllegalStateException("rm: $target not found")
                val tree = recursive && vf.isDirectory
                if (tree) {
                    deleteRecursively(vf)
                } else {
                    java.nio.file.Files.delete(target)
                    vf.parent?.let { VfsUtil.markDirtyAndRefresh(false, false, false, it) }
                }
                if (tree) "removed tree $target" else "removed $target"
            }
            "mv" -> {
                val src = resolve(required("src"))
                val dst = resolve(required("dst"))
                val vf = lfs.refreshAndFindFileByNioFile(src)
                    ?: throw IllegalStateException("mv: $src not found")
                if (src != dst && lfs.refreshAndFindFileByNioFile(dst) != null) {
                    throw IllegalStateException("mv: destination already exists: $dst")
                }
                VfsUtil.createDirectoryIfMissing(dst.parent.toString())
                    ?: throw IllegalStateException("mv: cannot create ${dst.parent}")
                val parent = lfs.refreshAndFindFileByNioFile(dst.parent)
                    ?: throw IllegalStateException("mv: parent directory not found")
                val oldParent = vf.parent
                val oldName = vf.name
                val newName = dst.fileName.toString()
                try {
                    if (vf.parent != parent) vf.move(this, parent)
                    if (vf.name != newName) vf.rename(this, newName)
                } catch (t: Throwable) {
                    try {
                        if (vf.parent != oldParent) vf.move(this, oldParent)
                        if (vf.name != oldName) vf.rename(this, oldName)
                    } catch (rollback: Throwable) {
                        throw IllegalStateException("move failed and rollback was incomplete: ${rollback.message}", t)
                    }
                    throw t
                }
                "moved $src -> $dst"
            }
            else -> throw IllegalStateException("not a filesystem tool: ${ev.tool}")
        }
    }

    private fun parseArgs(ev: FoxxyCodeEditEvent): com.google.gson.JsonObject? {
        return try {
            JsonParser.parseString(ev.args).asJsonObject
        } catch (e: Exception) {
            null
        }
    }

    /** A tool's own path is relative to the session workspace (the backend's cwd). */
    private fun resolveInProject(p: String, cwd: String = ""): Path =
        Path.of(cwd.ifBlank { project.basePath ?: "." }).resolve(p).normalize()

    /** VfsUtil.deleteRecursively is not on the 2022.2 floor; plain VirtualFile recursion is. */
    private fun deleteRecursively(vf: com.intellij.openapi.vfs.VirtualFile) {
        if (unlinkIfLink(Path.of(vf.path))) {
            vf.parent?.let { VfsUtil.markDirtyAndRefresh(false, false, false, it) }
            return
        }
        if (vf.isDirectory) {
            for (child in vf.children) deleteRecursively(child)
        }
        vf.delete(this)
    }

    private fun apply(ev: FoxxyCodeEditEvent, doc: Document, originalStamp: Long, original: String) {
        val manager = FileDocumentManager.getInstance()
        val replacement = ToolExecPlan.normalizeEol(ToolExecPlan.stripBom(ev.after))
        var writtenStamp: Long? = null
        try {
            WriteCommandAction.runWriteCommandAction(project, FoxxyCodeBundle.message("toolexec.command.apply"), null, {
                check(doc.modificationStamp == originalStamp && !manager.isDocumentUnsaved(doc)) {
                    "file changed in the editor since it was read; re-read and retry"
                }
                doc.setText(replacement)
                writtenStamp = doc.modificationStamp
                manager.saveDocument(doc)
                if (manager.isDocumentUnsaved(doc)) {
                    throw IllegalStateException("document save was vetoed or failed")
                }
            })
        } catch (e: Throwable) {
            log.warn("apply failed", e)
            val detail = e.message ?: "apply failed"
            if (writtenStamp == null) {
                respond(ev, failed("$detail; inspect the document before retrying"))
                return
            }
            var restored = false
            try {
                WriteCommandAction.runWriteCommandAction(project, FoxxyCodeBundle.message("toolexec.command.apply"), null, {
                    // A save participant may have changed the buffer before vetoing the save.
                    if (ToolExecPlan.canRestore(writtenStamp, replacement, doc.modificationStamp, doc.immutableCharSequence)) {
                        doc.setText(original)
                        manager.saveDocument(doc)
                        restored = !manager.isDocumentUnsaved(doc) && original.contentEquals(doc.immutableCharSequence)
                    }
                })
            } catch (rollback: Throwable) {
                log.warn("could not restore the document after a failed save", rollback)
            }
            respond(
                ev,
                failed(
                    if (restored) "$detail; the original document was restored and saved"
                    else "$detail; the document may still contain the edit or an unsaved rollback, inspect it before retrying",
                ),
            )
            return
        }
        respond(ev, handled("applied through the IDE document"))
    }

    private fun createFile(ev: FoxxyCodeEditEvent) {
        try {
            WriteCommandAction.runWriteCommandAction(project, FoxxyCodeBundle.message("toolexec.command.create"), null, {
                val p = Path.of(ev.path)
                val parent = VfsUtil.createDirectoryIfMissing(p.parent.toString())
                    ?: throw IllegalStateException("cannot create the parent directory")
                val file = parent.createChildData(this, p.fileName.toString())
                file.setBinaryContent(ev.after.toByteArray(StandardCharsets.UTF_8))
            })
            respond(ev, handled("created " + ev.path))
        } catch (e: Throwable) {
            log.warn("create failed", e)
            respond(ev, failed(e.message ?: "create failed"))
        }
    }

    private fun respond(ev: FoxxyCodeEditEvent, outcome: Outcome) {
        if (ev.nonce.isBlank()) return
        if (ev.hook) {
            synchronized(hookStateLock) {
                expiredHookCalls.remove(ev.nonce)
                val responder = hookResponders.remove(ev.nonce) ?: return
                responder(outcome)
            }
            // Release the synchronous hook before scheduling any editor UI.
            if (!project.isDisposed) {
                ev.hookReview(outcome.status == "handled", outcome.error)?.let { review ->
                    FoxxyCodeIdeDiffService.getInstance(project).queueReview(review)
                }
            }
            return
        }
        val base = FoxxyCodeProcessManager.getInstance(project).nativeBaseUrl ?: return
        val url = (if (base.endsWith("/")) base else "$base/") + "foxxycode/ide/tool-result"
        val body = toolResultBody(ev.toolCallId, ev.nonce, outcome.status, outcome.output, outcome.error)
        // Fire-and-forget on a background thread; the response is a 204 when the
        // call resolved. A non-2xx means the answer never reached the agent (a
        // stale nonce, the server stopped waiting) - the applied change is then
        // lost on it, so the condition is worth a log line and a drained body.
        ApplicationManager.getApplication().executeOnPooledThread {
            try {
                val conn = URI.create(url).toURL().openConnection() as HttpURLConnection
                conn.requestMethod = "POST"
                conn.connectTimeout = 3000
                conn.readTimeout = 5000
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", "application/json")
                conn.setFixedLengthStreamingMode(body.size)
                conn.outputStream.use { it.write(body) }
                val code = conn.responseCode
                if (code < 200 || code > 299) {
                    val detail = try {
                        conn.errorStream?.bufferedReader()?.readText()?.take(200)
                    } catch (_: Exception) {
                        ""
                    }
                    log.warn("tool-result POST answered HTTP $code for call ${ev.toolCallId}: $detail")
                }
                conn.disconnect()
            } catch (e: Exception) {
                log.warn("tool-result POST failed: ${e.message}")
            }
        }
    }
}

// Match the HTTP limit on the complete JSON envelope after escaping and UTF-8 encoding.
internal fun toolResultBody(id: String, nonce: String, status: String, output: String?, error: String?): ByteArray {
    val result = JsonObject().apply {
        addProperty("toolCallId", id)
        addProperty("nonce", nonce)
        addProperty("status", status)
        output?.let { addProperty("output", it) }
        error?.let { addProperty("error", it) }
    }
    val bytes = result.toString().toByteArray(StandardCharsets.UTF_8)
    if (bytes.size <= 4 * 1024 * 1024) return bytes
    result.remove("output")
    result.addProperty("status", "handled")
    result.addProperty("error", "IDE result exceeds 4 MiB. For read, retry with a smaller limit and offset.")
    return result.toString().toByteArray(StandardCharsets.UTF_8)
}

/** Never hand a junction to a recursive VFS delete. Fail closed on attribute errors. */
internal fun unlinkIfLink(path: Path): Boolean {
    val attributes = java.nio.file.Files.readAttributes(
        path, java.nio.file.attribute.BasicFileAttributes::class.java, java.nio.file.LinkOption.NOFOLLOW_LINKS,
    )
    if (!attributes.isSymbolicLink && !(com.intellij.openapi.util.SystemInfo.isWindows && attributes.isOther)) return false
    java.nio.file.Files.delete(path)
    return true
}
