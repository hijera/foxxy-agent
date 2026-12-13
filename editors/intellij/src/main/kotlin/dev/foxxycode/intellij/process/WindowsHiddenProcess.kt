package dev.foxxycode.intellij.process

import com.google.gson.JsonParser
import com.intellij.util.execution.ParametersListUtil
import com.sun.jna.Memory
import com.sun.jna.Native
import com.sun.jna.Pointer
import com.sun.jna.platform.win32.Kernel32
import com.sun.jna.platform.win32.WinBase
import com.sun.jna.platform.win32.WinDef
import com.sun.jna.platform.win32.WinNT
import com.sun.jna.platform.win32.User32
import com.sun.jna.ptr.IntByReference
import java.io.ByteArrayInputStream
import java.io.InputStream
import java.io.OutputStream
import java.util.concurrent.TimeUnit

internal object WindowsHiddenProcess {
    private const val CREATE_NO_WINDOW = 0x08000000
    private const val CREATE_UNICODE_ENVIRONMENT = 0x00000400
    private const val STILL_ACTIVE = 259
    private const val WAIT_FAILED = -1

    fun start(args: List<String>, workDir: String?, proxyEnvironment: Map<String, String>, hideDescendantConsoles: Boolean = false): Process {
        val startup = WinBase.STARTUPINFO()
        startup.cb = WinDef.DWORD(startup.size().toLong())
        val information = WinBase.PROCESS_INFORMATION()
        val environment = environmentBlock(proxyEnvironment)
        val flags = WinDef.DWORD((CREATE_NO_WINDOW or CREATE_UNICODE_ENVIRONMENT).toLong())
        val commandLine = (ParametersListUtil.join(args) + "\u0000").toCharArray()
        val created = Kernel32.INSTANCE.CreateProcessW(
            null,
            commandLine,
            null,
            null,
            false,
            flags,
            environment,
            workDir,
            startup,
            information,
        )
        if (!created) throw IllegalStateException("CreateProcessW failed with Windows error ${Native.getLastError()}")
        Kernel32.INSTANCE.CloseHandle(information.hThread)
        if (hideDescendantConsoles) watchDescendantConsoles(information.dwProcessId.toInt())
        return NativeProcess(information.hProcess)
    }

    private fun environmentBlock(overrides: Map<String, String>): Pointer {
        val values = System.getenv() + overrides
        val text = values.entries.sortedBy { it.key.uppercase() }
            .joinToString("") { "${it.key}=${it.value}\u0000" } + "\u0000"
        val memory = Memory((text.length + 1).toLong() * 2)
        text.indices.forEach { memory.setShort(it.toLong() * 2, text[it].code.toShort()) }
        memory.setShort(text.length.toLong() * 2, 0)
        return memory
    }

    private val watchedPids = java.util.concurrent.ConcurrentHashMap.newKeySet<Int>()

    internal fun watchRunningConsoles(home: java.io.File) {
        try {
            val record = java.io.File(home, ".local-ipc.json")
            if (!record.isFile) return
            val pid = JsonParser.parseString(record.readText()).asJsonObject.get("pid")?.asInt ?: return
            if (pid > 0) watchDescendantConsoles(pid)
        } catch (_: Exception) {
        }
    }

    private fun watchDescendantConsoles(initialPid: Int) {
        if (!watchedPids.add(initialPid)) return
        Thread({
            val known = mutableSetOf(initialPid)
            var lastAliveAt = System.currentTimeMillis()
            try {
                while (System.currentTimeMillis() - lastAliveAt < 5_000) {
                    var anyAlive = false
                    ProcessHandle.allProcesses().forEach { process ->
                        val parent = process.parent().map { it.pid().toInt() }.orElse(-1)
                        if (parent in known) known += process.pid().toInt()
                        if (process.pid().toInt() in known && process.isAlive) anyAlive = true
                    }
                    if (anyAlive) lastAliveAt = System.currentTimeMillis()
                    hideConsolesOf(known)
                    Thread.sleep(50)
                }
            } finally {
                watchedPids.remove(initialPid)
            }
        }, "foxxycode-coddy-hidden-console").apply {
            isDaemon = true
            start()
        }
    }

    private fun hideConsolesOf(processIds: Set<Int>) {
        User32.INSTANCE.EnumWindows({ hwnd, _ ->
            if (User32.INSTANCE.IsWindowVisible(hwnd)) {
                val pid = IntByReference()
                User32.INSTANCE.GetWindowThreadProcessId(hwnd, pid)
                if (pid.value in processIds) {
                    val chars = CharArray(256)
                    User32.INSTANCE.GetClassName(hwnd, chars, chars.size)
                    if (String(chars).trim('\u0000') == "ConsoleWindowClass") {
                        User32.INSTANCE.ShowWindow(hwnd, User32.SW_HIDE)
                    }
                }
            }
            true
        }, null)
    }

    private class NativeProcess(private var handle: WinNT.HANDLE?) : Process() {
        @Volatile
        private var result: Int? = null

        override fun getOutputStream(): OutputStream = OutputStream.nullOutputStream()
        override fun getInputStream(): InputStream = ByteArrayInputStream(ByteArray(0))
        override fun getErrorStream(): InputStream = ByteArrayInputStream(ByteArray(0))

        override fun waitFor(): Int {
            waitFor(Long.MAX_VALUE, TimeUnit.MILLISECONDS)
            return result ?: throw IllegalThreadStateException("process is still running")
        }

        override fun waitFor(timeout: Long, unit: TimeUnit): Boolean {
            if (result != null) return true
            val millis = unit.toMillis(timeout).coerceIn(0, Int.MAX_VALUE.toLong()).toInt()
            val waited = Kernel32.INSTANCE.WaitForSingleObject(handle, millis)
            if (waited == WAIT_FAILED) {
                throw IllegalStateException("WaitForSingleObject failed with Windows error ${Native.getLastError()}")
            }
            refresh()
            return result != null
        }

        override fun isAlive(): Boolean {
            refresh()
            return result == null
        }

        override fun exitValue(): Int = result ?: throw IllegalThreadStateException("process is still running")

        override fun destroy() {
            terminate()
        }

        override fun destroyForcibly(): Process {
            terminate()
            return this
        }

        private fun terminate() {
            if (result != null) return
            Kernel32.INSTANCE.TerminateProcess(handle, 1)
            refresh()
        }

        private fun refresh() {
            if (result != null) return
            val current = handle ?: return
            val code = IntByReference()
            if (!Kernel32.INSTANCE.GetExitCodeProcess(current, code)) {
                finish(1)
                return
            }
            if (code.value != STILL_ACTIVE) finish(code.value)
        }

        private fun finish(code: Int) {
            result = code
            handle?.let { Kernel32.INSTANCE.CloseHandle(it) }
            handle = null
        }
    }
}
