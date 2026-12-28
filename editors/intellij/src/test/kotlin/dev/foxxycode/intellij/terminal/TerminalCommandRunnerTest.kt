package dev.foxxycode.intellij.terminal

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import javax.swing.JPanel

class TerminalCommandRunnerTest {
    class FakeTextBuffer(var text: String = "") {
        var history = ""
        fun getHistoryBuffer() = this
        fun getLines() = history
        fun getScreenLines(): String = text
    }

    class FakeWidget : JPanel() {
        val commands = mutableListOf<String>()
        val buffer = FakeTextBuffer()

        fun executeCommand(line: String) {
            commands += line
            val suffix = line.substringAfter("echo FOXXYCODE_START_").substringBefore(";")
            buffer.history = "user@box$ $line\nFOXXYCODE_START_$suffix\nnative terminal output"
            buffer.text = "FOXXYCODE_EXIT_${suffix}_0\nFOXXYCODE_DONE_$suffix\n"
        }

        fun getTerminalTextBuffer(): FakeTextBuffer = buffer
    }

    class RunningWidget : JPanel() {
        val commands = mutableListOf<String>()
        private val buffer = FakeTextBuffer()

        fun executeCommand(line: String) {
            commands += line
            buffer.text += "user@box$ $line\n"
        }

        fun getTerminalTextBuffer(): FakeTextBuffer = buffer
    }

    class ChangingWidget : JPanel() {
        private val buffer = FakeTextBuffer()
        private val commands = mutableListOf<String>()
        var reads = 0

        fun executeCommand(line: String) {
            commands += line
            buffer.text += "user@box$ $line\n"
        }

        fun getTerminalTextBuffer(): FakeTextBuffer {
            reads++
            if (reads == 2) {
                val suffix = commands.single().substringAfter("FOXXYCODE_START_").substringBefore(";")
                buffer.text += "FOXXYCODE_START_$suffix\ndelayed output\nFOXXYCODE_EXIT_${suffix}_0\nFOXXYCODE_DONE_$suffix\n"
            }
            return buffer
        }
    }

    class BrokenWidget : JPanel() {
        fun executeCommand(line: String): Unit = throw IllegalStateException("terminal API changed: $line")
    }

    @Test
    fun `native widget receives the command and markers and returns its output`() {
        val widget = FakeWidget()
        val result = FoxxyCodeTerminalCommandRunner.runWidget(widget, "echo native-terminal-ok", 1_000)
        assertTrue(result.handled)
        assertEquals("", result.error)
        assertEquals("native terminal output\n(exit code 0)", result.output)
        assertEquals(1, widget.commands.size)
        assertTrue(widget.commands.single().contains("echo native-terminal-ok"))
    }

    @Test
    fun powershellReportsNativeFailureInsideScriptBlock() {
        val widget = FakeWidget()
        FoxxyCodeTerminalCommandRunner.runWidget(widget, "pwsh -NoProfile -Command 'exit 7'", 1000, powershell = true)
        val line = widget.commands.single()
        val process = try {
            ProcessBuilder("pwsh", "-NoProfile", "-NonInteractive", "-Command", line)
                .redirectErrorStream(true).start()
        } catch (e: java.io.IOException) {
            org.junit.Assume.assumeNoException("pwsh unavailable", e)
            return
        }
        val screen = process.inputStream.bufferedReader().use { it.readText() }
        assertEquals(screen, 0, process.waitFor())
        val suffix = line.substringAfter("echo FOXXYCODE_START_").substringBefore(";")
        val output = TerminalCommandOutput.extract(
            screen, "FOXXYCODE_START_$suffix", "FOXXYCODE_DONE_$suffix", "FOXXYCODE_EXIT_${suffix}_",
        )
        assertTrue(screen, output.endsWith("(exit code 7)"))
    }

    @Test
    fun powershellSendsOneStatementAndQuotesApostrophes() {
        val widget = FakeWidget()
        val result = FoxxyCodeTerminalCommandRunner.runWidget(widget, "echo 'hi'", 1000, powershell = true)
        assertTrue(widget.commands.single().contains("echo ''hi''"))
        assertEquals("native terminal output\n(exit code 0)", result.output)
    }

    @Test
    fun `a changing terminal screen is polled until the marker appears`() {
        val widget = ChangingWidget()
        val result = FoxxyCodeTerminalCommandRunner.runWidget(widget, "echo later", 1_000)
        assertTrue(result.handled)
        assertEquals("delayed output\n(exit code 0)", result.output)
        assertEquals(2, widget.reads)
    }

    @Test
    fun `a long command stays owned by the terminal instead of falling back twice`() {
        val widget = RunningWidget()
        val result = FoxxyCodeTerminalCommandRunner.runWidget(widget, "sleep 120", 1)
        assertTrue(result.handled)
        assertTrue(result.error.contains("command still running in the IDE terminal"))
        assertEquals(1, widget.commands.size)
    }

    @Test
    fun `an expired call is not submitted to the terminal`() {
        val widget = FakeWidget()
        val result = FoxxyCodeTerminalCommandRunner.runWidget(widget, "echo must-not-run", 50_000, deadlineMs = 1)
        assertTrue(result.handled)
        assertTrue(result.error.contains("not submitted"))
        assertTrue(widget.commands.isEmpty())
    }

    @Test
    fun `an ambiguous submission never falls back to local execution`() {
        val result = FoxxyCodeTerminalCommandRunner.runWidget(BrokenWidget(), "echo hi", 1_000)
        assertTrue(result.handled)
        assertTrue(result.error.contains("unknown"))
    }
}
