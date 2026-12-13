package dev.foxxycode.intellij.process

import com.intellij.openapi.util.SystemInfo
import com.google.gson.JsonParser
import dev.foxxycode.intellij.FoxxyCodeBundle
import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.util.concurrent.TimeUnit

internal const val DEFAULT_CODDY_DAEMON_PORT = 12345

internal fun coddyDaemonPort(fixedPort: Int): Int =
    if (fixedPort in 1..65535) fixedPort else DEFAULT_CODDY_DAEMON_PORT

internal fun coddyFrontendExtensionInstalled(home: File): Boolean {
    return try {
        val record = File(home, "extensions/foxxycode-intellij.json")
        JsonParser.parseString(record.readText()).asJsonObject.get("enabled")?.asBoolean == true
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
        val code = conn.responseCode
        conn.disconnect()
        code in 200..299 || code == 401 || code == 403
    } catch (_: Exception) {
        false
    }
}

internal class CoddyDaemonLauncher(
    private val binary: File,
    private val workspace: String?,
    private val home: File,
    private val extraArgs: List<String>,
    private val frontendExtension: File?,
    private val proxyEnvironment: Map<String, String>,
    private val portAvailable: (Int, String) -> Boolean = PortUtil::isAvailable,
    private val extensionInstalled: (File) -> Boolean = ::coddyFrontendExtensionInstalled,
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
            if (frontendExtension == null || extensionInstalled(home)) return url
            runCommand(stopCommand())
            val output = runCommand(launchCommand(host, fixedPort))
            return awaitReady(url, output, checkCancelled)
        }
        val port = coddyDaemonPort(fixedPort)
        if (!portAvailable(port, host)) {
            if (waitUntilReady(url, now() + 3_000, checkCancelled)) return url
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.portInUse", port.toString()))
        }
        val output = runCommand(launchCommand(host, fixedPort))
        return awaitReady(url, output, checkCancelled)
    }

    fun restart(host: String, fixedPort: Int, checkCancelled: () -> Unit): String {
        val url = daemonUrl(host, fixedPort)
        val command = mutableListOf(binary.absolutePath, "serve", "restart", "--home", home.absolutePath)
        val output = runCommand(command)
        return awaitReady(url, output, checkCancelled)
    }

    private fun stopCommand(): List<String> =
        listOf(binary.absolutePath, "serve", "stop", "--home", home.absolutePath)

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
