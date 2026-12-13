package dev.foxxycode.intellij.process

import com.intellij.openapi.util.SystemInfo
import com.google.gson.JsonObject
import com.google.gson.JsonParser
import dev.foxxycode.intellij.FoxxyCodeBundle
import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import java.util.zip.ZipFile

internal const val DEFAULT_CODDY_DAEMON_PORT = 12345

internal fun coddyDaemonPort(fixedPort: Int): Int =
    if (fixedPort in 1..65535) fixedPort else DEFAULT_CODDY_DAEMON_PORT

internal fun coddyDaemonReady(baseUrl: String): Boolean {
    return try {
        val conn = URI.create(baseUrl + "coddy/config").toURL().openConnection() as HttpURLConnection
        conn.connectTimeout = 1500
        conn.readTimeout = 1500
        conn.requestMethod = "GET"
        val code = conn.responseCode
        conn.disconnect()
        code in 200..299 || code == 401 || code == 403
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

internal fun syncCoddyFrontendExtension(baseUrl: String, packageFile: File) {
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
        if (current != null && (currentSha != pkg.sha256 || currentVersion != pkg.version)) {
            coddyExtensionRequest(url, "/coddy/extensions/foxxycode-intellij", "DELETE")
        }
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
    private val runCommand: (List<String>) -> String = { args ->
        runCoddyDaemonProcess(args, workspace, proxyEnvironment)
    },
    private val now: () -> Long = System::currentTimeMillis,
    private val sleep: (Long) -> Unit = { Thread.sleep(it) },
) {
    fun attachOrStart(host: String, fixedPort: Int, checkCancelled: () -> Unit): String {
        val url = daemonUrl(host, fixedPort)
        if (ready(url)) {
            syncExtension(url)
            return url
        }
        val port = coddyDaemonPort(fixedPort)
        if (!portAvailable(port, host)) {
            if (waitUntilReady(url, now() + 3_000, checkCancelled)) return url
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.portInUse", port.toString()))
        }
        val output = runCommand(launchCommand(host, fixedPort))
        val readyUrl = awaitReady(url, output, checkCancelled)
        syncExtension(readyUrl)
        return readyUrl
    }

    fun restart(host: String, fixedPort: Int, checkCancelled: () -> Unit): String {
        val url = daemonUrl(host, fixedPort)
        val command = mutableListOf(binary.absolutePath, "serve", "restart", "--home", home.absolutePath)
        val output = runCommand(command)
        val readyUrl = awaitReady(url, output, checkCancelled)
        syncExtension(readyUrl)
        return readyUrl
    }

    private fun syncExtension(baseUrl: String) {
        if (SystemInfo.isWindows) WindowsHiddenProcess.watchRunningConsoles(home)
        frontendExtension?.let { syncExtension(baseUrl, it) }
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

private fun runCoddyDaemonProcess(args: List<String>, workspace: String?, proxyEnvironment: Map<String, String>): String {
    val process = if (SystemInfo.isWindows) {
        WindowsHiddenProcess.start(args, workspace, proxyEnvironment, hideDescendantConsoles = true)
    } else {
        val builder = ProcessBuilder(args)
        builder.directory(File(workspace ?: System.getProperty("user.home")))
        builder.environment().putAll(proxyEnvironment)
        builder.redirectErrorStream(true)
        builder.start()
    }
    if (!process.waitFor(30, TimeUnit.SECONDS)) {
        process.destroyForcibly()
        throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", "command timeout"))
    }
    return process.inputStream.bufferedReader().use { it.readText() }.trim()
}
