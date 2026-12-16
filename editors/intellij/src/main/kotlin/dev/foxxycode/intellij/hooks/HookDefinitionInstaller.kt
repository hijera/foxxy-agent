package dev.foxxycode.intellij.hooks

import com.google.gson.GsonBuilder
import com.google.gson.JsonArray
import com.google.gson.JsonElement
import com.google.gson.JsonObject
import com.google.gson.JsonParser
import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.nio.charset.StandardCharsets
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.nio.file.attribute.PosixFilePermission

/** Adds and removes only this IDE instance's handlers in Coddy's user-scope hooks.json. */
object HookDefinitionInstaller {
    private const val MARKER = "--foxxycode-hook="
    private val gson = GsonBuilder().setPrettyPrinting().create()
    private val jvmLocks = java.util.concurrent.ConcurrentHashMap<String, Any>()

    private fun tokenFile(home: File, id: String): File = File(home, ".foxxycode-hook-$id.token")

    fun install(
        home: File,
        id: String,
        java: File,
        classPath: File,
        url: String,
        token: String,
        isAlive: (String, String, String) -> Boolean? = ::alive,
        tools: String,
        firstPrompt: Boolean,
    ) {
        if (tools.isEmpty() && !firstPrompt) return remove(home, id)
        withLock(home) { file ->
            val inspected = read(file)
            var root = inspected.deepCopy()
            val checked = mutableMapOf<String, Boolean>()
            // ToolExecute and FirstPrompt can share one server. Keep both
            // registrations on timeouts or other uncertain errors.
            removeManagedMatching(root) { other, endpoint, credential ->
                other == id || checked.getOrPut(other) {
                    endpoint.isBlank() || (isAlive(endpoint, credential, other) == false &&
                        isAlive(endpoint, credential, other) == false)
                }
            }
            // An editor saving hooks.json need not take our lock. Merge its
            // latest revision and discard probes for a superseded definition.
            val revision = read(file)
            if (revision != inspected) {
                checked.clear()
                root = revision.deepCopy()
                removeManagedMatching(root) { other, _, _ -> other == id }
            }
            val hooks = objectAt(root, "hooks")
            val credential = tokenFile(home, id)
            writePrivateFile(credential, token)
            if (tools.isNotEmpty()) addExecutor(hooks, "ToolExecute", tools, java, classPath, url, credential.absolutePath, id)
            if (firstPrompt) addExecutor(hooks, "FirstPrompt", "*", java, classPath, url, credential.absolutePath, id)
            write(file, root, revision)
            checked.forEach { (other, stale) -> if (stale) tokenFile(home, other).delete() }
        }
    }

    fun remove(home: File, id: String) {
        val file = File(home, "hooks.json")
        if (!home.isDirectory) return
        withLock(home) {
            if (file.isFile) {
                val revision = read(file)
                val root = revision.deepCopy()
                removeManagedMatching(root) { other, _, _ -> other == id }
                write(file, root, revision)
            }
            tokenFile(home, id).delete()
        }
    }

    private fun addExecutor(
        hooks: JsonObject,
        event: String,
        matcher: String,
        java: File,
        classPath: File,
        url: String,
        token: String,
        id: String,
    ) {
        val handler = JsonObject().apply {
            addProperty("type", "command")
            if (event == "ToolExecute") addProperty("failClosed", true)
            addProperty("command", java.absolutePath)
            add("args", JsonArray().apply {
                add("-cp")
                add(classPath.absolutePath)
                add(FoxxyCodeHookProcess::class.java.name)
                add(url)
                add(token)
                add(MARKER + id)
            })
        }
        val group = JsonObject().apply {
            addProperty("matcher", matcher)
            add("hooks", JsonArray().apply { add(handler) })
        }
        val groups = hooks.getAsJsonArray(event) ?: JsonArray().also { hooks.add(event, it) }
        groups.add(group)
    }

    /** Remove only matching handlers, retaining unrelated user groups. */
    private fun removeManagedMatching(root: JsonObject, drop: (markerId: String, url: String, credential: String) -> Boolean) {
        val hooks = root.getAsJsonObject("hooks") ?: return
        val hadEvents = hooks.size() > 0
        for (event in hooks.entrySet().toList()) {
            val groups = event.value?.takeIf { it.isJsonArray }?.asJsonArray ?: continue
            val hadGroups = groups.size() > 0
            for (group in groups.toList()) {
                if (!group.isJsonObject) continue
                val handlers = group.asJsonObject.getAsJsonArray("hooks") ?: continue
                val managed = handlers.filter { handler ->
                    handler.isJsonObject && handler.dropPredicate(drop)
                }
                if (managed.isEmpty()) continue
                managed.forEach { handlers.remove(it) }
                if (handlers.size() == 0) groups.remove(group)
            }
            if (hadGroups && groups.size() == 0) hooks.remove(event.key)
        }
        if (hadEvents && hooks.size() == 0) root.remove("hooks")
    }

    private fun JsonElement.dropPredicate(drop: (markerId: String, url: String, credential: String) -> Boolean): Boolean {
        val args = asJsonObject.getAsJsonArray("args") ?: return false
        val markerIdx = args.indexOfFirst { it.isJsonPrimitive && it.asString.startsWith(MARKER) }
        if (markerIdx < 2) return false
        val markerId = args[markerIdx].asString.removePrefix(MARKER)
        val url = args.get(markerIdx - 2)?.takeIf { it.isJsonPrimitive }?.asString.orEmpty()
        val credential = args.get(markerIdx - 1)?.takeIf { it.isJsonPrimitive }?.asString.orEmpty()
        // VS Code quotes arguments after powershell.exe -Command.
        fun decode(value: String): String =
            if (asJsonObject.get("command")?.asString == "powershell.exe") value.removeSurrounding("'").replace("''", "'")
            else value
        return drop(markerId, decode(url), decode(credential))
    }

    private fun alive(url: String, credential: String, id: String): Boolean? = try {
        val token = File(credential).readText(StandardCharsets.UTF_8).trim()
        val conn = URI.create(url).toURL().openConnection() as HttpURLConnection
        conn.connectTimeout = 500
        conn.readTimeout = 500
        conn.instanceFollowRedirects = false
        conn.requestMethod = "GET"
        conn.setRequestProperty("X-FoxxyCode-Token", token)
        val body = if (conn.responseCode == 200) conn.inputStream.bufferedReader().use { it.readText() } else ""
        val identity = if (body.isBlank()) null else JsonParser.parseString(body).asJsonObject
        identity?.get("service")?.asString == "foxxycode-coddy-hook" && identity.get("id")?.asString == id
    } catch (_: java.net.ConnectException) {
        false
    } catch (_: java.io.FileNotFoundException) {
        false
    } catch (_: Exception) {
        null
    }

    private fun objectAt(root: JsonObject, key: String): JsonObject {
        val existing = root.get(key)
        if (existing == null || existing.isJsonNull) return JsonObject().also { root.add(key, it) }
        if (!existing.isJsonObject) throw IllegalArgumentException("$key in ${FoxxyCodeHookService.HOOKS_FILE} must be an object")
        return existing.asJsonObject
    }

    private fun read(file: File): JsonObject {
        if (!file.exists()) return JsonObject()
        val parsed = JsonParser.parseString(file.readText(StandardCharsets.UTF_8))
        if (!parsed.isJsonObject) throw IllegalArgumentException("${file.name} must contain a JSON object")
        return parsed.asJsonObject
    }

    private fun write(file: File, root: JsonObject, revision: JsonObject) {
        if (root == revision) return
        writePrivateFile(file, gson.toJson(root) + "\n") {
            check(read(file) == revision) { "hooks.json changed during update" }
        }
    }

    // Never truncate an existing credential in place. Its permissions may have
    // changed, and a reader may still have the previous file open.
    private fun writePrivateFile(file: File, content: String, beforeMove: () -> Unit = {}) {
        val temp = Files.createTempFile(file.parentFile.toPath(), ".foxxycode-", ".tmp")
        try {
            try {
                Files.setPosixFilePermissions(temp, setOf(PosixFilePermission.OWNER_READ, PosixFilePermission.OWNER_WRITE))
            } catch (_: UnsupportedOperationException) {
                // On non-POSIX filesystems the new file inherits the directory ACL.
            }
            Files.writeString(temp, content, StandardCharsets.UTF_8)
            beforeMove()
            try {
                Files.move(temp, file.toPath(), StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING)
            } catch (_: java.nio.file.AtomicMoveNotSupportedException) {
                Files.move(temp, file.toPath(), StandardCopyOption.REPLACE_EXISTING)
            }
        } finally {
            Files.deleteIfExists(temp)
        }
    }

    private fun withLock(home: File, block: (File) -> Unit) {
        home.mkdirs()
        val key = home.absoluteFile.normalize().path
        val mutex = jvmLocks.computeIfAbsent(key) { Any() }
        synchronized(mutex) {
            val lock = File(home, ".foxxycode-hooks.lock")
            var acquired = false
            var attempts = 0
            val owner = "${ProcessHandle.current().pid()}:${System.currentTimeMillis()}"
            while (!acquired && attempts < 100) {
                attempts++
                try {
                    Files.createFile(lock.toPath())
                    lock.writeText(owner)
                    acquired = true
                } catch (_: java.nio.file.FileAlreadyExistsException) {
                    val stale = try {
                        val pid = lock.readText().trim().substringBefore(':').toLongOrNull()
                        val alive = pid?.let { ProcessHandle.of(it).map { handle -> handle.isAlive }.orElse(false) } == true
                        val old = System.currentTimeMillis() - lock.lastModified() > 60_000
                        (pid != null && !alive) || old
                    } catch (_: Exception) {
                        false
                    }
                    if (stale) lock.delete()
                    Thread.sleep(50)
                }
            }
            if (!acquired) throw IllegalStateException("could not lock ${lock.absolutePath}")
            try {
                block(File(home, FoxxyCodeHookService.HOOKS_FILE))
            } finally {
                try {
                    if (lock.readText().trim() == owner) lock.delete()
                } catch (_: Exception) {
                }
            }
        }
    }
}
