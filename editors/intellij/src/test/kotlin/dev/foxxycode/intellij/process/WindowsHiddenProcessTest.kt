package dev.foxxycode.intellij.process

import com.intellij.openapi.util.SystemInfo
import java.io.File
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class WindowsHiddenProcessTest {
    @Test
    fun `hidden process runs and returns its exit code`() {
        assumeTrue(SystemInfo.isWindows)
        val cmd = File(File(System.getenv("SystemRoot"), "System32"), "cmd.exe")
        val process = WindowsHiddenProcess.start(listOf(cmd.absolutePath, "/c", "exit", "0"), null, emptyMap())
        try {
            assertTrue("hidden process did not exit", process.waitFor(10, TimeUnit.SECONDS))
            assertEquals(0, process.exitValue())
        } finally {
            process.destroyForcibly()
        }
    }
}
