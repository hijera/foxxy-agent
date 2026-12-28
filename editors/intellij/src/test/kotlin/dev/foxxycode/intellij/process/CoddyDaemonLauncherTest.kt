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
    fun restoredWindowSharesOnlyTheSameIdeLaunchAndCannotRestartItsOwner() {
        val home = java.nio.file.Files.createTempDirectory("coddy-restore").toFile()
        val owner = File(home, "owner").apply { mkdir() }
        val guest = File(home, "guest").apply { mkdir() }
        val process = ProcessHandle.current()
        val binary = File(process.info().command().get())
        val extension = File(home, "extension.zip").apply { createNewFile() }
        val shared = CoddyIdeLaunch(binary, extension)
        val url = "http://127.0.0.1:12345/"
        val args = listOf("-H=127.0.0.1", "-P=12345", "-home=$home", "-cwd=$owner", "-add-extension=$extension")
        fun save(flags: List<String> = args, version: String = "1.4.95") {
            File(home, "serve.json").writeText(com.google.gson.Gson().toJson(mapOf(
                "pid" to process.pid(), "worker_pid" to process.pid(), "args" to flags, "version" to version,
            )))
        }
        save()
        assertFalse(matchesCoddyDaemon(home, guest.path, url))
        assertTrue(matchesCoddyDaemon(home, guest.path, url, shared))
        val launcher = CoddyDaemonLauncher(binary, guest.path, home, emptyList(), extension, emptyMap(),
            ready = { true }, shared = shared, syncExtension = { _, _ -> }, runCommand = { error("must only attach") })
        assertEquals(url, launcher.attachOrStart("127.0.0.1", 0) {})
        assertEquals(url, launcher.restart("127.0.0.1", 0) {})
        assertFalse(matchesCoddyDaemon(home, guest.path, url, shared.copy(binary = extension)))
        save(args.dropLast(1) + "-add-extension=$binary")
        assertFalse(matchesCoddyDaemon(home, guest.path, url, shared))
        save(args + "-config=custom.yaml")
        assertFalse(matchesCoddyDaemon(home, guest.path, url, shared))
        save(version = "1.4.60")
        assertFalse(matchesCoddyDaemon(home, guest.path, url, shared))
    }

    @Test
    fun rejectsForeignDaemonBeforeSyncOrRestart() {
        var synced = false
        var restarted = false
        val launcher = launcher(ready = { true }, owns = { false },
            runCommand = { restarted = true; "" }, syncExtension = { _, _ -> synced = true })
        assertThrows(IllegalStateException::class.java) { launcher.attachOrStart("127.0.0.1", 16001) {} }
        assertThrows(IllegalStateException::class.java) { launcher.restart("127.0.0.1", 16001) {} }
        assertFalse(synced)
        assertFalse(restarted)
    }

    @Test
    fun dispatcherMustOwnEndpointHomeAndProject() {
        val home = java.nio.file.Files.createTempDirectory("coddy-test").toFile()
        val project = File(home, "a=b").apply { mkdir() }
        val url = "http://127.0.0.1:12345/"
        val record = File(home, "serve.json")
        val args = listOf("-H=127.0.0.1", "-P=12345", "-home=$home", "-cwd=$project")
        fun save(pid: Long, flags: List<String>, worker: Long = ProcessHandle.current().pid()) {
            record.writeText(com.google.gson.Gson().toJson(mapOf("pid" to pid, "worker_pid" to worker, "args" to flags)))
        }
        assertFalse(matchesCoddyDaemon(home, project.path, url))
        save(ProcessHandle.current().pid(), args)
        assertTrue(matchesCoddyDaemon(home, project.path, url))
        assertFalse(matchesCoddyDaemon(home, home.path, url))
        assertFalse(matchesCoddyDaemon(home, project.path, "http://127.0.0.1:12346/"))
        save(ProcessHandle.current().pid(), args + "-home=$project")
        assertFalse(matchesCoddyDaemon(home, project.path, url))
        save(ProcessHandle.current().pid(), args, worker = 0)
        assertFalse(matchesCoddyDaemon(home, project.path, url))
        save(-1, args)
        assertFalse(matchesCoddyDaemon(home, project.path, url))
    }

    @Test
    fun daemonArgumentsAreNotExpandedByTheWindowsShell() {
        org.junit.Assume.assumeTrue(com.intellij.openapi.util.SystemInfo.isWindows)
        val java = File(System.getProperty("java.home"), "bin/java.exe")
        val value = "First Last & %PATH%"
        val output = runCoddyDaemonProcess(
            listOf(java.absolutePath, "-Dfoxxy.path=$value", "-XshowSettings:properties", "-version"),
            null, emptyMap(),
        )
        assertTrue(output.contains("foxxy.path = $value"))
    }

    @Test
    fun lateDaemonHonorsLaunchSettingsAndSyncsOnce() {
        for (reject in listOf(false, true)) {
            var probes = 0
            var syncs = 0
            val launcher = launcher(
                ready = { ++probes > 1 },
                portAvailable = { _, _ -> false },
                runCommand = { error("must attach") },
                syncExtension = { _, _ -> syncs++ },
            )
            if (reject) {
                assertThrows(IllegalStateException::class.java) {
                    launcher.attachOrStart("127.0.0.1", 16001, true) {}
                }
                assertEquals(0, syncs)
            } else {
                launcher.attachOrStart("127.0.0.1", 16001) {}
                assertEquals(1, syncs)
            }
        }
    }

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
    fun `an attached daemon synchronizes the frontend extension`() {
        var syncedUrl = ""
        val launcher = launcher(
            syncExtension = { url, _ -> syncedUrl = url },
            ready = { true },
            runCommand = { error("no second serve") },
        )
        assertEquals("http://127.0.0.1:16001/", launcher.attachOrStart("127.0.0.1", 16001) {})
        assertEquals("http://127.0.0.1:16001/", syncedUrl)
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
    fun `changed restart settings refuse to attach to the old daemon`() {
        val launcher = launcher(ready = { true }, runCommand = { error("must not launch") })
        assertThrows(IllegalStateException::class.java) {
            launcher.attachOrStart("127.0.0.1", 16001, rejectAttached = true) {}
        }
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
            val body = """{"httpserver":{}}""".toByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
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
        owns: (String) -> Boolean = { true },
        syncExtension: (String, File) -> Unit = { _, _ -> },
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
        syncExtension = syncExtension,
        portAvailable = portAvailable,
        ready = ready,
        owns = owns,
        runCommand = runCommand,
        now = now,
        sleep = sleep,
    )
}
