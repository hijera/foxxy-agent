package dev.foxxycode.intellij.process

import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetSocketAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class CoddyDaemonLauncherTest {
    @Test
    fun `configured port finds the daemon and zero uses the shared default`() {
        assertEquals(12345, coddyDaemonPort(0))
        assertEquals(16001, coddyDaemonPort(16001))
        assertEquals(12345, coddyDaemonPort(65536))
    }

    @Test
    fun `an existing daemon is reused without another serve command`() {
        var launched = false
        val launcher = launcher(ready = { true }, runCommand = { launched = true; "" })
        assertEquals("http://127.0.0.1:16001/", launcher.attachOrStart("127.0.0.1", 16001) {})
        assertFalse(launched)
    }

    @Test
    fun `a daemon without the frontend extension is restarted with it`() {
        val commands = mutableListOf<List<String>>()
        val launcher = launcher(
            extensionInstalled = { false },
            ready = { true },
            runCommand = { commands += it; "restarted" },
        )
        assertEquals("http://127.0.0.1:16001/", launcher.attachOrStart("127.0.0.1", 16001) {})
        assertEquals(2, commands.size)
        assertEquals(listOf(File("coddy").absolutePath, "serve", "stop", "--home", File("home").absolutePath), commands[0])
        assertTrue(commands[1].contains("-d"))
        assertTrue(commands[1].contains("--add-extension"))
    }

    @Test
    fun `first window starts a daemon with the shared port and frontend extension`() {
        var command = listOf<String>()
        var daemonReady = false
        val launcher = launcher(
            ready = { daemonReady },
            runCommand = { command = it; daemonReady = true; "started" },
        )
        assertEquals("http://127.0.0.1:16001/", launcher.attachOrStart("127.0.0.1", 16001) {})
        assertEquals(
            listOf(
                File("coddy").absolutePath,
                "serve", "-d", "-H", "127.0.0.1", "-P", "16001",
                "--cwd", File("workspace").absolutePath,
                "--home", File("home").absolutePath,
                "--add-extension", File("extension.zip").absolutePath,
                "--log-level", "debug",
            ),
            command,
        )
        assertFalse(command.contains("--plan-no-self-run=true"))
    }

    @Test
    fun `a concurrent launch waits for the dispatcher another window started`() {
        var daemonReady = false
        val launcher = launcher(
            ready = { daemonReady },
            runCommand = { daemonReady = true; "dispatcher already running" },
        )
        assertEquals("http://127.0.0.1:12345/", launcher.attachOrStart("127.0.0.1", 0) {})
    }

    @Test
    fun `a busy non coddy port is reported before starting a daemon`() {
        var launched = false
        var time = 0L
        val launcher = launcher(
            portAvailable = { _, _ -> false },
            ready = { false },
            runCommand = { launched = true; "" },
            now = { time },
            sleep = { time += it },
        )
        val error = assertThrows(IllegalStateException::class.java) {
            launcher.attachOrStart("127.0.0.1", 16001) {}
        }
        assertTrue(error.message.orEmpty().contains("16001"))
        assertFalse(launched)
    }

    @Test
    fun `restart uses the dispatcher recorded for the same home`() {
        var command = listOf<String>()
        val launcher = launcher(
            ready = { true },
            runCommand = { command = it; "restarted" },
        )
        assertEquals("http://127.0.0.1:16001/", launcher.restart("127.0.0.1", 16001) {})
        assertEquals(
            listOf(File("coddy").absolutePath, "serve", "restart", "--home", File("home").absolutePath),
            command,
        )
    }

    @Test
    fun `readiness uses the coddy API rather than an arbitrary listener`() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/coddy/config") { exchange ->
            exchange.sendResponseHeaders(200, -1)
            exchange.close()
        }
        server.start()
        try {
            val url = "http://127.0.0.1:${server.address.port}/"
            assertTrue(coddyDaemonReady(url))
        } finally {
            server.stop(0)
        }
        val wrong = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        wrong.createContext("/coddy/config") { exchange ->
            exchange.sendResponseHeaders(404, -1)
            exchange.close()
        }
        wrong.start()
        try {
            assertFalse(coddyDaemonReady("http://127.0.0.1:${wrong.address.port}/"))
        } finally {
            wrong.stop(0)
        }
    }

    private fun launcher(
        ready: (String) -> Boolean,
        runCommand: (List<String>) -> String,
        extensionInstalled: (File) -> Boolean = { true },
        portAvailable: (Int, String) -> Boolean = { _, _ -> true },
        now: () -> Long = System::currentTimeMillis,
        sleep: (Long) -> Unit = {},
    ) = CoddyDaemonLauncher(
        binary = File("coddy"),
        workspace = File("workspace").absolutePath,
        home = File("home"),
        extraArgs = listOf("--log-level", "debug"),
        frontendExtension = File("extension.zip"),
        proxyEnvironment = emptyMap(),
        extensionInstalled = extensionInstalled,
        portAvailable = portAvailable,
        ready = ready,
        runCommand = runCommand,
        now = now,
        sleep = sleep,
    )
}
