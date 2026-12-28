package dev.foxxycode.intellij.editor

import com.google.gson.JsonArray
import com.google.gson.JsonObject
import com.intellij.openapi.Disposable
import com.intellij.openapi.util.Disposer
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.diagnostic.logger
import com.intellij.openapi.editor.EditorFactory
import com.intellij.openapi.editor.event.SelectionEvent
import com.intellij.openapi.editor.event.SelectionListener
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.fileEditor.FileEditorManager
import com.intellij.openapi.fileEditor.FileEditorManagerEvent
import com.intellij.openapi.fileEditor.FileEditorManagerListener
import com.intellij.openapi.project.Project
import com.intellij.openapi.vfs.LocalFileSystem
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.util.Alarm
import dev.foxxycode.intellij.process.FoxxyCodeProcessManager
import dev.foxxycode.intellij.settings.FoxxyCodeSettings
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URI
import java.nio.file.Path
import java.nio.charset.StandardCharsets

internal fun scopedEditorFile(root: Path, file: String): Boolean = try {
    Path.of(file).toRealPath().startsWith(root)
} catch (_: Exception) {
    false
}

internal fun bufferPayload(path: String, text: String, dirty: Boolean): JsonObject {
    val bytes = text.toByteArray(StandardCharsets.UTF_8)
    var start = (bytes.size - 8192).coerceAtLeast(0)
    while (start < bytes.size && (bytes[start].toInt() and 0xc0) == 0x80) start++
    return JsonObject().apply {
        addProperty("path", path)
        addProperty("text", String(bytes, start, bytes.size - start, StandardCharsets.UTF_8))
        addProperty("originalBytes", bytes.size)
        addProperty("dirty", dirty)
    }
}

internal const val MAX_EDITOR_STATE_BODY_BYTES = 120 * 1024

internal fun trimEditorStateToBudget(payload: JsonObject) {
    val buffers = payload.getAsJsonArray("buffers") ?: return
    while (buffers.size() > 0 && payload.toString().toByteArray(StandardCharsets.UTF_8).size > MAX_EDITOR_STATE_BODY_BYTES) {
        buffers.remove(buffers.size() - 1)
    }
}

/**
 * Reports the set of open editor tabs and the focused file to the foxxycode backend
 * (POST /foxxycode/ide/editor-state) whenever the editor selection changes. The backend
 * injects the latest snapshot into each agent turn so the model knows which files the user
 * is actively viewing — the same "open tabs" context other coding agents provide.
 *
 * Mirrors the lifecycle of [dev.foxxycode.intellij.diff.FoxxyCodeIdeDiffService]:
 * [startIfNeeded] wires the message-bus subscription once the server base URL is known.
 * Gated by [FoxxyCodeSettings.State.trackOpenFiles] (default true). Registered as a projectService.
 */
class FoxxyCodeEditorContextService(private val project: Project) : Disposable {
    private val log = logger<FoxxyCodeEditorContextService>()
    // The snapshot must be taken on the EDT: FileEditorManager.getSelectedTextEditor asserts
    // the dispatch thread (a read action on a pooled thread is not enough), so the debounce
    // lands on the Swing thread and only the HTTP POST moves to the pool.
    private val alarm = Alarm(Alarm.ThreadToUse.SWING_THREAD, this)

    private var listeners: Disposable? = null
    private var lastPayload: String? = null
    private val postLock = Object()

    /** Subscribes to editor changes (idempotent) and pushes an initial snapshot. */
    fun startIfNeeded() {
        lastPayload = null
        if (listeners == null) {
            val owner = Disposer.newDisposable()
            listeners = owner
            val conn = project.messageBus.connect(owner)
            conn.subscribe(
                FileEditorManagerListener.FILE_EDITOR_MANAGER,
                object : FileEditorManagerListener {
                    override fun fileOpened(source: FileEditorManager, file: VirtualFile) = schedule()
                    override fun fileClosed(source: FileEditorManager, file: VirtualFile) = schedule()
                    override fun selectionChanged(event: FileEditorManagerEvent) = schedule()
                },
            )
            // Text-selection tracking: the debounce plus the lastPayload dedupe keep
            // the POST rate bounded even though selection events fire constantly.
            EditorFactory.getInstance().eventMulticaster.addSelectionListener(
                object : SelectionListener {
                    override fun selectionChanged(e: SelectionEvent) {
                        if (e.editor.project === project) schedule()
                    }
                },
                owner,
            )
        }
        schedule()
    }

    override fun dispose() = stop()

    fun stop() {
        listeners?.let { Disposer.dispose(it) }
        listeners = null
        alarm.cancelAllRequests()
    }

    private fun schedule() {
        if (project.isDisposed) return
        alarm.cancelAllRequests()
        alarm.addRequest({ report() }, DEBOUNCE_MS)
    }

    /**
     * Pushes a snapshot that also carries the open buffers' document text - the
     * pre-send enrichment the SPA asks for through the browser panel's
     * `window.foxxycodeBeforeSend` bridge. Runs off the EDT (a JCEF query
     * thread), hops to the Swing thread for the editor reads, and POSTs
     * synchronously so the caller can send its message on a fresh snapshot.
     * The push carries paths and buffer contents, so it honours the same
     * [FoxxyCodeSettings.State.trackOpenFiles] switch the periodic report does.
     */
    fun pushWithBuffers(snapshotId: String = "") {
        if (project.isDisposed) return
        if (!FoxxyCodeSettings.getInstance().state.trackOpenFiles) return
        val base = FoxxyCodeProcessManager.getInstance(project).nativeBaseUrl ?: return
        var payload: String? = null
        val capture = {
            if (!project.isDisposed) {
                val fem = FileEditorManager.getInstance(project)
                val open = fem.openFiles.filter { it.fileSystem is LocalFileSystem }.map { it.path }
                val active = fem.selectedFiles.firstOrNull { it.fileSystem is LocalFileSystem }?.path ?: ""
                val ordered = LinkedHashSet<String>()
                if (active.isNotBlank()) ordered.add(active)
                ordered.addAll(open)
                val json = JsonObject().apply {
                    add("openFiles", JsonArray().apply { ordered.forEach { add(it) } })
                    addProperty("activeFile", active)
                    addProperty("workspace", project.basePath.orEmpty())
                    if (snapshotId.isNotBlank()) addProperty("snapshotId", snapshotId)
                    currentSelection(fem)?.let { add("selection", it) }
                    add("buffers", openBuffers(fem))
                }
                trimEditorStateToBudget(json)
                payload = json.toString()
            }
        }
        if (ApplicationManager.getApplication().isDispatchThread) capture()
        else ApplicationManager.getApplication().invokeAndWait(capture)
        val body = payload ?: return
        val url = (if (base.endsWith("/")) base else "$base/") + "foxxycode/ide/editor-state"
        post(url, body)
    }

    /** FirstPrompt context for Coddy, whose backend has no FoxxyCode editor-state route. */
    fun firstPromptContext(cwd: String): String {
        if (project.isDisposed || !FoxxyCodeSettings.getInstance().state.trackOpenFiles) return ""
        val root = runCatching { Path.of(cwd).toRealPath() }.getOrNull() ?: return ""
        val allowed = { path: String -> scopedEditorFile(root, path) }
        var payload: JsonObject? = null
        val capture = {
            if (!project.isDisposed) {
                val fem = FileEditorManager.getInstance(project)
                val open = fem.openFiles.filter { it.fileSystem is LocalFileSystem }.map { it.path }.filter(allowed)
                val active = fem.selectedFiles.firstOrNull { it.fileSystem is LocalFileSystem }?.path?.takeIf(allowed) ?: ""
                val ordered = LinkedHashSet<String>()
                if (active.isNotBlank()) ordered.add(active)
                ordered.addAll(open)
                payload = JsonObject().apply {
                    add("openFiles", JsonArray().apply { ordered.forEach { add(it) } })
                    addProperty("activeFile", active)
                    addProperty("workspace", cwd)
                    currentSelection(fem)?.takeIf { allowed(it.get("file").asString) }?.let { add("selection", it) }
                    add("buffers", openBuffers(fem, allowed))
                }
            }
        }
        if (ApplicationManager.getApplication().isDispatchThread) capture() else ApplicationManager.getApplication().invokeAndWait(capture)
        val body = payload ?: return ""
        return "<foxxycode_ide_context>\n$body\n</foxxycode_ide_context>"
    }

    /**
     * The document text of every open local buffer, the active one first; capped
     * like the backend (8 KiB per buffer, 8 buffers) so the POST stays small.
     */
    private fun openBuffers(fem: FileEditorManager, allowed: (String) -> Boolean = { true }): JsonArray {
        val arr = JsonArray()
        var total = 0
        val ordered = LinkedHashSet<com.intellij.openapi.vfs.VirtualFile>()
        fem.selectedFiles.firstOrNull { it.fileSystem is LocalFileSystem }?.let { ordered.add(it) }
        fem.openFiles.filterTo(ordered) { it.fileSystem is LocalFileSystem }
        for (vf in ordered) {
            if (arr.size() >= 8) break
            if (!allowed(vf.path)) continue
            val fdm = FileDocumentManager.getInstance()
            val doc = fdm.getDocument(vf) ?: continue
            val item = bufferPayload(vf.path, doc.immutableCharSequence.toString(), fdm.isDocumentUnsaved(doc))
            val size = item.get("text").asString.toByteArray(StandardCharsets.UTF_8).size
            if (total + size > 32 * 1024) continue
            total += size
            arr.add(item)
        }
        return arr
    }

    /** Runs on the EDT (see [alarm]); snapshots the editor state and posts it off-thread. */
    private fun report() {
        if (project.isDisposed) return
        if (!FoxxyCodeSettings.getInstance().state.trackOpenFiles) return
        val base = FoxxyCodeProcessManager.getInstance(project).nativeBaseUrl ?: return

        val fem = FileEditorManager.getInstance(project)
        val open = fem.openFiles.filter { it.fileSystem is LocalFileSystem }.map { it.path }
        val active = fem.selectedFiles.firstOrNull { it.fileSystem is LocalFileSystem }?.path ?: ""
        val snapshot = Snapshot(open, active, currentSelection(fem))

        // De-duplicate, keeping the active file first (mirrors the VSCode reporter).
        val ordered = LinkedHashSet<String>()
        if (snapshot.activeFile.isNotBlank()) ordered.add(snapshot.activeFile)
        ordered.addAll(snapshot.openFiles)

        val body = JsonObject().apply {
            add("openFiles", JsonArray().apply { ordered.forEach { add(it) } })
            addProperty("activeFile", snapshot.activeFile)
            addProperty("workspace", project.basePath.orEmpty())
            snapshot.selection?.let { add("selection", it) }
        }.toString()
        if (body == lastPayload) return
        lastPayload = body

        val url = (if (base.endsWith("/")) base else "$base/") + "foxxycode/ide/editor-state"
        ApplicationManager.getApplication().executeOnPooledThread { post(url, body) }
    }

    private fun post(url: String, body: String) {
        synchronized(postLock) {
            try {
                val conn = URI.create(url).toURL().openConnection() as HttpURLConnection
                conn.requestMethod = "POST"
                conn.connectTimeout = 3000
                conn.readTimeout = 5000
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", "application/json")
                OutputStreamWriter(conn.outputStream, StandardCharsets.UTF_8).use { it.write(body) }
                conn.responseCode // trigger the request
                conn.disconnect()
            } catch (e: Exception) {
                log.warn("editor-state POST failed: ${e.message}")
            }
        }
    }

    /** The current text selection in the focused editor (EDT only: the getter asserts it). */
    private fun currentSelection(fem: FileEditorManager): JsonObject? {
        val editor = fem.selectedTextEditor ?: return null
        val sel = editor.selectionModel
        val text = sel.selectedText ?: return null
        if (text.isBlank()) return null
        val doc = editor.document
        val vf = FileDocumentManager.getInstance().getFile(doc) ?: return null
        if (vf.fileSystem !is LocalFileSystem) return null
        val startLine0 = doc.getLineNumber(sel.selectionStart)
        val endLine0 = doc.getLineNumber(sel.selectionEnd)
        val endAtLineStart = sel.selectionEnd == doc.getLineStartOffset(endLine0)
        return SelectionPayload.build(vf.path, startLine0, endLine0, endAtLineStart, text)
    }

    private data class Snapshot(
        val openFiles: List<String>,
        val activeFile: String,
        val selection: JsonObject?,
    )

    companion object {
        private const val DEBOUNCE_MS = 300

        fun getInstance(project: Project): FoxxyCodeEditorContextService =
            project.getService(FoxxyCodeEditorContextService::class.java)
    }
}
