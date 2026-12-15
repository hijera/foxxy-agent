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
        isAlive: (String, String, String) -> Boolean = ::alive,
    ) {
        withLock(home) { file ->
            val root = read(file)
            // This instance's own stale group goes first, then the groups of
            // instances that died without a dispose (a crashed IDE): a hook
            // process pointed at a dead port would spawn and fail on every
            // matching tool call. Groups of other live instances answer their
            // probe and survive.
            removeManaged(root, id)
            pruneStaleInstances(root, home, isAlive)
            val hooks = objectAt(root, "hooks")
            val credential = tokenFile(home, id)
            credential.writeText(token, StandardCharsets.UTF_8)
            try {
                Files.setPosixFilePermissions(credential.toPath(), setOf(PosixFilePermission.OWNER_READ, PosixFilePermission.OWNER_WRITE))
            } catch (_: UnsupportedOperationException) {
            }
            addExecutor(hooks, "ToolExecute", "write|edit|apply_patch|run_command|read|mkdir|rm|mv|touch", java, classPath, url, credential.absolutePath, id)
            addExecutor(hooks, "FirstPrompt", "*", java, classPath, url, credential.absolutePath, id)
            write(file, root)
        }
    }

    fun remove(home: File, id: String) {
        val file = File(home, "hooks.json")
        if (!home.isDirectory) return
        withLock(home) {
            if (file.isFile) {
                val root = read(file)
                removeManaged(root, id)
                write(file, root)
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

    private fun removeManaged(root: JsonObject, id: String) {
        removeManagedMatching(root, null) { markerId, _, _ -> markerId == id }
    }

    /**
     * Drops the managed handlers of instances that are not serving their endpoint
     * any more. Runs under the same lock as the install, once per panel start.
     */
    private fun pruneStaleInstances(root: JsonObject, home: File, isAlive: (String, String, String) -> Boolean) {
        removeManagedMatching(root, home) { id, url, credential ->
            if (url.isBlank()) return@removeManagedMatching true
            var healthy = false
            repeat(2) {
                if (!healthy) healthy = isAlive(url, credential, id)
            }
            !healthy
        }
    }

    /**
     * Removes managed handlers the [drop] predicate calls for. A handler is
     * managed when its args carry the `--foxxycode-hook=<id>` marker; its
     * endpoint url sits two args before the marker (`-cp, classpath, class,
     * url, token, marker`). Nothing without the marker is ever touched.
     */
    private fun removeManagedMatching(root: JsonObject, home: File?, drop: (markerId: String, url: String, credential: String) -> Boolean) {
        val hooks = root.getAsJsonObject("hooks") ?: return
        for (event in hooks.entrySet().toList()) {
            val groups = event.value?.takeIf { it.isJsonArray }?.asJsonArray ?: continue
            for (group in groups.toList()) {
                if (!group.isJsonObject) continue
                val handlers = group.asJsonObject.getAsJsonArray("hooks") ?: continue
                val managed = handlers.filter { handler ->
                    handler.isJsonObject && handler.dropPredicate(drop)
                }
                managed.forEach {
                    if (home != null) tokenFile(home, it.managedId()).delete()
                    handlers.remove(it)
                }
                if (handlers.size() == 0) groups.remove(group)
            }
            if (groups.size() == 0) hooks.remove(event.key)
        }
        if (hooks.size() == 0) root.remove("hooks")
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

    private fun JsonElement.managedId(): String {
        val args = asJsonObject.getAsJsonArray("args") ?: return ""
        return args.firstOrNull { it.isJsonPrimitive && it.asString.startsWith(MARKER) }?.asString?.removePrefix(MARKER).orEmpty()
    }

    private fun alive(url: String, credential: String, id: String): Boolean = try {
        val token = File(credential).readText(StandardCharsets.UTF_8).trim()
        val conn = URI.create(url).toURL().openConnection() as HttpURLConnection
        conn.connectTimeout = 500
        conn.readTimeout = 500
        conn.requestMethod = "GET"
        conn.setRequestProperty("X-FoxxyCode-Token", token)
        val body = if (conn.responseCode == 200) conn.inputStream.bufferedReader().use { it.readText() } else ""
        val identity = if (body.isBlank()) null else JsonParser.parseString(body).asJsonObject
        identity?.get("service")?.asString == "foxxycode-coddy-hook" && identity.get("id")?.asString == id
    } catch (_: Exception) {
        false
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

    private fun write(file: File, root: JsonObject) {
        file.parentFile.mkdirs()
        val temp = Files.createTempFile(file.parentFile.toPath(), ".hooks-", ".tmp")
        try {
            Files.writeString(temp, gson.toJson(root) + "\n", StandardCharsets.UTF_8)
            try {
                Files.setPosixFilePermissions(temp, setOf(PosixFilePermission.OWNER_READ, PosixFilePermission.OWNER_WRITE))
            } catch (_: UnsupportedOperationException) {
            }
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
