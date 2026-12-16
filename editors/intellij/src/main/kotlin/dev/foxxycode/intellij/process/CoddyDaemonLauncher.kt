package dev.foxxycode.intellij.process

import com.intellij.openapi.util.SystemInfo
import com.google.gson.JsonObject
import com.google.gson.JsonParser
import dev.foxxycode.intellij.FoxxyCodeBundle
import dev.foxxycode.intellij.binary.FoxxyCodeBinaryResolver
import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import java.util.zip.ZipFile

internal const val DEFAULT_CODDY_DAEMON_PORT = 12345

internal fun coddyDaemonPort(fixedPort: Int): Int =
    if (fixedPort in 1..65535) fixedPort else DEFAULT_CODDY_DAEMON_PORT

// Coddy records the flags it actually starts with as -name=value entries.
// A healthy /coddy/config alone can belong to another project's dispatcher.
internal data class CoddyIdeLaunch(val binary: File, val extension: File)

internal fun matchesCoddyDaemon(home: File, workspace: String?, url: String, shared: CoddyIdeLaunch? = null): Boolean {
    return try {
        val record = JsonParser.parseString(File(home, "serve.json").readText()).asJsonObject
        // The dispatcher stays alive between failed worker launches. During
        // that gap a healthy endpoint can already belong to another project.
        fun live(field: String): Boolean {
            val pid = record.get(field)?.asLong ?: return false
            return pid > 0 && ProcessHandle.of(pid).map { it.isAlive }.orElse(false)
        }
        if (!live("pid") || !live("worker_pid")) return false
        val args = record.getAsJsonArray("args")?.map { it.asString } ?: return false
        fun flag(vararg names: String): String? = args.lastOrNull {
            it.substringBefore('=').trimStart('-') in names
        }?.substringAfter('=')
        val endpoint = URI.create(url)
        val recordedHome = flag("home") ?: return false
        val cwd = flag("cwd") ?: return false
        if (workspace.isNullOrBlank() || cwd.isBlank() || flag("H", "host") != endpoint.host ||
            flag("P", "port")?.toIntOrNull() != endpoint.port || File(recordedHome).canonicalFile != home.canonicalFile
        ) return false
        if (File(cwd).canonicalFile == File(workspace).canonicalFile) return true

        // A second panel can select its own session folder via desktop_workspace.
        // Only share our own local, standard launch, never a CLI or another IDE's server.
        if (shared == null || endpoint.host !in setOf("127.0.0.1", "localhost") || args.size != 5) return false
        if (!FoxxyCodeBinaryResolver.supportsCoddyVersion(record.get("version")?.asString.orEmpty(), 95)) return false
        val extension = flag("add-extension") ?: return false
        if (File(extension).canonicalFile != shared.extension.canonicalFile || !shared.extension.isFile) return false
        val binary = shared.binary.canonicalFile
        listOf("pid", "worker_pid").all { field ->
            val command = ProcessHandle.of(record.get(field).asLong).get().info().command().orElse(null)
            command != null && File(command).canonicalFile == binary
        }
    } catch (_: Exception) {
        false
    }
}

internal fun coddyDaemonReady(baseUrl: String): Boolean {
    return try {
        val conn = URI.create(baseUrl + "coddy/config").toURL().openConnection() as HttpURLConnection
        conn.connectTimeout = 1500
        conn.readTimeout = 1500
        conn.requestMethod = "GET"
        conn.instanceFollowRedirects = false
        val code = conn.responseCode
        val body = if (code in 200..299) conn.inputStream.bufferedReader().use { it.readText() } else ""
        conn.disconnect()
        if (code !in 200..299 || body.isBlank()) return false
        val config = JsonParser.parseString(body).asJsonObject
        config.has("agent") || config.has("httpserver") || config.has("models")
    } catch (_: Exception) {
        false
    }
}

private data class CoddyExtensionPackage(val version: String, val sha256: String, val bytes: ByteArray)

private fun readCoddyExtensionPackage(file: File): CoddyExtensionPackage {
    val bytes = file.readBytes()
    val digest = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
    val manifest = ZipFile(file).use { zip ->
        val entry = zip.getEntry("manifest.json") ?: error("manifest.json is missing")
        zip.getInputStream(entry).bufferedReader().use { it.readText() }
    }
    val json = JsonParser.parseString(manifest).asJsonObject
    if (json.get("id")?.asString != "foxxycode-intellij") error("unexpected extension id")
    return CoddyExtensionPackage(json.get("version")?.asString ?: error("extension version is missing"), digest, bytes)
}

private val coddyExtensionLocks = java.util.concurrent.ConcurrentHashMap<String, Any>()

internal fun syncCoddyFrontendExtension(baseUrl: String, packageFile: File) {
    val key = baseUrl.trimEnd('/')
    val mutex = coddyExtensionLocks.computeIfAbsent(key) { Any() }
    synchronized(mutex) {
        val lockPath = File(System.getProperty("java.io.tmpdir"), "foxxycode-extension-${Integer.toHexString(key.hashCode())}.lock")
        java.io.RandomAccessFile(lockPath, "rw").use { lockFile ->
            lockFile.channel.use { channel ->
                channel.lock().use {
                    syncCoddyFrontendExtensionLocked(key, packageFile)
                }
            }
        }
    }
}

private fun syncCoddyFrontendExtensionLocked(baseUrl: String, packageFile: File) {
    try {
        val pkg = readCoddyExtensionPackage(packageFile)
        val url = baseUrl.trimEnd('/')
        val current = try {
            val body = coddyExtensionRequest(url, "/coddy/extensions", "GET")
            if (body.isBlank()) null else JsonParser.parseString(body).asJsonObject.getAsJsonArray("items")?.firstOrNull { item ->
                item.isJsonObject && item.asJsonObject.get("id")?.asString == "foxxycode-intellij"
            }?.asJsonObject
        } catch (_: Exception) {
            null
        }
        val currentSha = current?.get("sha256")?.asString.orEmpty()
        val currentVersion = current?.get("version")?.asString.orEmpty()
        val enabled = current?.get("enabled")?.asBoolean == true
        if (currentSha == pkg.sha256 && currentVersion == pkg.version && enabled) return
        // Upload before enabling and never delete the working package first. If
        // the host refuses replacement, the old package remains available and
        // the panel continues with the compatibility code it already had.
        if (currentSha != pkg.sha256 || currentVersion != pkg.version) {
            coddyExtensionRequest(url, "/coddy/extensions", "POST", pkg.bytes, "application/zip")
        }
        val enable = JsonObject().apply {
            addProperty("sha256", pkg.sha256)
            addProperty("enabled", true)
            addProperty("accept_risk", true)
        }.toString().toByteArray(Charsets.UTF_8)
        coddyExtensionRequest(url, "/coddy/extensions/foxxycode-intellij", "PUT", enable, "application/json")
    } catch (e: Exception) {
        throw IllegalStateException(FoxxyCodeBundle.message("process.error.extensionUpdate", e.message ?: e.toString()), e)
    }
}

private fun coddyExtensionRequest(
    baseUrl: String,
    path: String,
    method: String,
    body: ByteArray? = null,
    contentType: String? = null,
): String {
    val conn = URI.create(baseUrl + path).toURL().openConnection() as HttpURLConnection
    conn.requestMethod = method
    conn.connectTimeout = 3000
    conn.readTimeout = 5000
    if (body != null) {
        conn.doOutput = true
        conn.setRequestProperty("Content-Type", contentType ?: "application/octet-stream")
        conn.outputStream.use { it.write(body) }
    }
    val code = conn.responseCode
    val text = try {
        (if (code in 200..299) conn.inputStream else conn.errorStream)?.bufferedReader()?.use { it.readText() }.orEmpty()
    } catch (_: Exception) {
        ""
    }
    conn.disconnect()
    if (code !in 200..299) throw IllegalStateException("Coddy extension API $method $path answered HTTP $code: $text")
    return text
}

internal class CoddyDaemonLauncher(
    private val binary: File,
    private val workspace: String?,
    private val home: File,
    private val extraArgs: List<String>,
    private val frontendExtension: File?,
    private val proxyEnvironment: Map<String, String>,
    private val portAvailable: (Int, String) -> Boolean = PortUtil::isAvailable,
    private val syncExtension: (String, File) -> Unit = ::syncCoddyFrontendExtension,
    private val ready: (String) -> Boolean = ::coddyDaemonReady,
    private val owns: (String) -> Boolean = { matchesCoddyDaemon(home, workspace, it) },
    private val shared: CoddyIdeLaunch? = null,
    private val runCommand: (List<String>) -> String = { args ->
        runCoddyDaemonProcess(args, workspace, proxyEnvironment)
    },
    private val now: () -> Long = System::currentTimeMillis,
    private val sleep: (Long) -> Unit = { Thread.sleep(it) },
) {
    private fun requireOwner(url: String) {
        if (!owns(url) && (shared == null || !matchesCoddyDaemon(home, workspace, url, shared))) {
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.coddyLaunchConflict", url))
        }
    }

    fun attachOrStart(host: String, fixedPort: Int, rejectAttached: Boolean = false, checkCancelled: () -> Unit): String {
        val url = daemonUrl(host, fixedPort)
        fun attach(): String {
            if (rejectAttached) {
                throw IllegalStateException(FoxxyCodeBundle.message("process.error.coddyLaunchConflict", url))
            }
            requireOwner(url)
            syncExtension(url)
            return url
        }
        if (ready(url)) return attach()
        val port = coddyDaemonPort(fixedPort)
        if (!portAvailable(port, host)) {
            if (waitUntilReady(url, now() + 3_000, checkCancelled)) return attach()
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.portInUse", port.toString()))
        }
        val output = runCommand(launchCommand(host, fixedPort))
        val readyUrl = awaitReady(url, output, checkCancelled)
        requireOwner(readyUrl)
        syncExtension(readyUrl)
        return readyUrl
    }

    fun restart(host: String, fixedPort: Int, checkCancelled: () -> Unit): String {
        val url = daemonUrl(host, fixedPort)
        // A guest window may reconnect, but must never restart another project's process.
        if (!owns(url)) {
            requireOwner(url)
            return attachOrStart(host, fixedPort, checkCancelled = checkCancelled)
        }
        val command = mutableListOf(binary.absolutePath, "serve", "restart", "--home", home.absolutePath)
        val output = runCommand(command)
        val readyUrl = awaitReady(url, output, checkCancelled)
        if (!owns(readyUrl)) throw IllegalStateException(FoxxyCodeBundle.message("process.error.coddyLaunchConflict", readyUrl))
        syncExtension(readyUrl)
        return readyUrl
    }

    private fun syncExtension(baseUrl: String) {
        if (SystemInfo.isWindows) WindowsHiddenProcess.watchRunningConsoles(home)
        frontendExtension?.let {
            try {
                syncExtension(baseUrl, it)
            } catch (e: Exception) {
                com.intellij.openapi.diagnostic.Logger.getInstance("FoxxyCode").warn("Coddy frontend compatibility sync failed; using the installed package", e)
            }
        }
    }

    private fun launchCommand(host: String, fixedPort: Int): List<String> {
        val port = coddyDaemonPort(fixedPort)
        return buildList {
            add(binary.absolutePath)
            addAll(listOf("serve", "-d", "-H", host, "-P", port.toString()))
            workspace?.let { addAll(listOf("--cwd", it)) }
            addAll(listOf("--home", home.absolutePath))
            frontendExtension?.let { addAll(listOf("--add-extension", it.absolutePath)) }
            addAll(extraArgs)
        }
    }

    private fun awaitReady(url: String, launchOutput: String, checkCancelled: () -> Unit): String {
        val deadline = now() + 30_000
        if (waitUntilReady(url, deadline, checkCancelled)) return url
        val detail = launchOutput.ifBlank { "timeout" }
        throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", detail))
    }

    private fun waitUntilReady(url: String, deadline: Long, checkCancelled: () -> Unit): Boolean {
        while (now() < deadline) {
            checkCancelled()
            if (ready(url)) return true
            sleep(300)
        }
        return ready(url)
    }

    private fun daemonUrl(host: String, fixedPort: Int): String =
        "http://$host:${coddyDaemonPort(fixedPort)}/"
}

internal fun runCoddyDaemonProcess(args: List<String>, workspace: String?, proxyEnvironment: Map<String, String>): String {
    val outputFile = if (SystemInfo.isWindows) {
        java.nio.file.Files.createTempFile("foxxycode-coddy-launch-", ".log").toFile()
    } else {
        null
    }
    try {
        // Keep the argument vector intact, including shell metacharacters in paths.
        val builder = ProcessBuilder(args)
            .directory(File(workspace ?: System.getProperty("user.home")))
            .redirectErrorStream(true)
        builder.environment().putAll(proxyEnvironment)
        if (outputFile != null) builder.redirectOutput(outputFile)
        val process = builder.start()
        if (SystemInfo.isWindows) WindowsHiddenProcess.watchDescendantConsoles(process.pid().toInt())
        val output = if (outputFile == null) {
            java.util.concurrent.CompletableFuture.supplyAsync {
                process.inputStream.bufferedReader().use { it.readText() }
            }
        } else null
        if (!process.waitFor(30, TimeUnit.SECONDS)) {
            process.destroyForcibly()
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", "command timeout"))
        }
        val text = if (outputFile != null) outputFile.readText().trim() else output!!.get(5, TimeUnit.SECONDS).trim()
        if (process.exitValue() != 0) {
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", text.ifBlank { "exit ${process.exitValue()}" }))
        }
        return text
    } finally {
        outputFile?.delete()
    }
}
