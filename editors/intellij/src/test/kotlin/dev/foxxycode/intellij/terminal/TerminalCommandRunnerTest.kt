package dev.foxxycode.intellij.terminal

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import javax.swing.JPanel

class TerminalCommandRunnerTest {
    class FakeTextBuffer(var text: String = "") {
        fun getScreenLines(): String = text
    }

    class FakeWidget : JPanel() {
        val commands = mutableListOf<String>()
        val buffer = FakeTextBuffer()

        fun executeCommand(line: String) {
            commands += line
            buffer.text += when {
                line == "echo native-terminal-ok" -> "user@box$ $line\nnative terminal output\n"
                line.startsWith("echo FOXXYCODE_EXIT_") -> {
                    val marker = line.removePrefix("echo ").removeSuffix("\$?")
                    "user@box$ $line\n${marker}0\n"
                }
                line.startsWith("echo FOXXYCODE_DONE_") -> {
                    val marker = line.removePrefix("echo ")
                    "user@box$ $line\n$marker\n"
                }
                else -> ""
            }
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
                val exit = commands[1].removePrefix("echo ").removeSuffix("\$?")
                val done = commands[2].removePrefix("echo ")
                buffer.text += "delayed output\n${exit}0\n$done\n"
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
        assertEquals(3, widget.commands.size)
        assertEquals("echo native-terminal-ok", widget.commands[0])
        assertTrue(widget.commands[1].startsWith("echo FOXXYCODE_EXIT_"))
        assertTrue(widget.commands[2].startsWith("echo FOXXYCODE_DONE_"))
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
        assertEquals(3, widget.commands.size)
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
    fun `a changed terminal API declines before local execution takes over`() {
        val result = FoxxyCodeTerminalCommandRunner.runWidget(BrokenWidget(), "echo hi", 1_000)
        assertFalse(result.handled)
    }
}
