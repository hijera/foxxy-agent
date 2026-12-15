package dev.foxxycode.intellij.terminal

import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.diagnostic.logger
import com.intellij.openapi.project.Project
import java.awt.Component
import java.util.UUID

/** Runs a bounded delegated command in a visible IDE terminal tab. */
object FoxxyCodeTerminalCommandRunner {
    private val log = logger<FoxxyCodeTerminalCommandRunner>()

    data class Result(val handled: Boolean, val output: String = "", val error: String = "")

    private const val TAB_PREFIX = "FoxxyCode: "
    private const val POLL_MS = 200L
    private const val SHELL_STARTUP_MS = 800L

    fun run(project: Project, command: String, workDir: String?, timeoutMs: Long, deadlineMs: Long = 0): Result {
        // Only submit commands when the configured shell's quoting rules are known.
        val shell = runCatching {
            val cls = Class.forName("org.jetbrains.plugins.terminal.TerminalProjectOptionsProvider")
            val options = cls.getMethod("getInstance", Project::class.java).invoke(null, project)
            val path = cls.getMethod("getShellPath").invoke(options) as String
            path.trim().trim('"').substringAfterLast('/').substringAfterLast('\\').lowercase().removeSuffix(".exe")
        }.getOrNull()
        val powershell = when (shell) {
            "powershell", "pwsh" -> true
            "sh", "bash", "zsh", "dash" -> false
            else -> return Result(handled = false)
        }
        if (command.any { it.isISOControl() }) return Result(handled = false)
        val widget: Component = try {
            createWidget(project, command, workDir)
        } catch (t: Throwable) {
            log.debug("terminal widget unavailable: $t")
            return Result(handled = false)
        }
        Thread.sleep(SHELL_STARTUP_MS)
        return runWidget(widget, command, timeoutMs, deadlineMs, powershell)
    }

    internal fun runWidget(widget: Component, command: String, timeoutMs: Long, deadlineMs: Long = 0, powershell: Boolean = false): Result {
        if (deadlineMs > 0 && System.currentTimeMillis() >= deadlineMs) {
            return Result(handled = true, error = "command was not submitted: the IDE execution deadline expired")
        }
        val suffix = UUID.randomUUID().toString().replace("-", "")
        val doneMarker = "FOXXYCODE_DONE_$suffix"
        val exitMarker = "FOXXYCODE_EXIT_${suffix}_"
        val startMarker = "FOXXYCODE_START_$suffix"
        // One parsed statement: a program reading stdin cannot eat the status commands.
        val line = if (powershell) {
            // The invocation can succeed even when a native program failed.
            // Read status within the block, on a fresh line after any comment.
            val quoted = command.replace("'", "''")
            val script = "'\$global:LASTEXITCODE = 0; $quoted' + [char]10 + " +
                "'if (\$?) { \$code = 0 } elseif (\$LASTEXITCODE) { \$code = \$LASTEXITCODE } else { \$code = 1 }; " +
                "echo \"`n$exitMarker\$code\"'"
            "echo $startMarker; & ([scriptblock]::Create($script)); echo $doneMarker"
        } else {
            val quoted = command.replace("'", "'\\''")
            "echo $startMarker; (eval '$quoted'); printf '\\n$exitMarker%s\\n$doneMarker\\n' \"\$?\""
        }
        val submit = try {
            widget.javaClass.getMethod("executeCommand", String::class.java)
        } catch (_: NoSuchMethodException) {
            return Result(handled = false)
        }
        try {
            if (deadlineMs > 0 && System.currentTimeMillis() >= deadlineMs) {
                return Result(handled = true, error = "command was not submitted: the IDE execution deadline expired")
            }
            submit.invoke(widget, line)
        } catch (t: Throwable) {
            log.debug("terminal command send failed: $t")
            return Result(handled = true, error = "terminal submission outcome unknown; inspect the terminal before retrying")
        }
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            val screen = readScreen(widget)
            if (TerminalCommandOutput.completed(screen, doneMarker)) {
                val rows = screen.lines()
                val start = rows.indexOfLast { it.trim() == startMarker }
                val body = rows.drop(start + 1).joinToString("\n")
                val prefix = if (start < 0) "[terminal history truncated]\n" else ""
                return Result(handled = true, output = prefix + TerminalCommandOutput.extract(body, startMarker, doneMarker, exitMarker))
            }
            try {
                Thread.sleep(POLL_MS)
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
                return Result(handled = true, error = "terminal wait interrupted; inspect the terminal before retrying")
            }
        }
        return Result(
            handled = true,
            error = "command still running in the IDE terminal after ${timeoutMs / 1000}s; " +
                "check the Terminal tool window for its output",
        )
    }

    private fun createWidget(project: Project, command: String, workDir: String?): Component {
        var widget: Component? = null
        ApplicationManager.getApplication().invokeAndWait {
            val cls = Class.forName("org.jetbrains.plugins.terminal.TerminalView")
            val view = cls.getMethod("getInstance", Project::class.java).invoke(null, project)
            val tabName = (TAB_PREFIX + command).take(60)
            widget = createLocalShellWidget(view, workDir ?: project.basePath, tabName)
        }
        return widget ?: throw IllegalStateException("no terminal widget")
    }

    private fun readScreen(widget: Component): String {
        return try {
            val buffer = widget.javaClass.getMethod("getTerminalTextBuffer").invoke(widget) ?: return ""
            val visible = buffer.javaClass.getMethod("getScreenLines").invoke(buffer) as? String ?: ""
            if (!visible.contains("FOXXYCODE_DONE_")) return visible
            val history = runCatching {
                val lines = buffer.javaClass.getMethod("getHistoryBuffer").invoke(buffer)
                lines.javaClass.getMethod("getLines").invoke(lines) as String
            }.getOrDefault("")
            history + "\n" + visible
        } catch (t: Throwable) {
            ""
        }
    }
}

internal fun createLocalShellWidget(view: Any, workDir: String?, tabName: String): Component? =
    view.javaClass.getMethod("createLocalShellWidget", String::class.java, String::class.java)
        .invoke(view, workDir, tabName) as? Component

/** Pure screen-scraping of a delegated terminal run; unit-tested without the platform. */
object TerminalCommandOutput {
    fun completed(screen: String, doneMarker: String = "FOXXYCODE_DONE"): Boolean {
        return screen.replace("\r\n", "\n").split('\n').any { it.trim() == doneMarker }
    }

    fun extract(
        screen: String,
        command: String,
        doneMarker: String = "FOXXYCODE_DONE",
        exitMarker: String = "FOXXYCODE_EXIT_",
    ): String {
        val lines = screen.replace("\r\n", "\n").split('\n')
        val doneAt = lines.indexOfLast { it.trim() == doneMarker }
        val cmdAt = lines.indexOfLast { it.contains(command) && !it.contains(doneMarker) && !it.contains(exitMarker) }
        if (doneAt < 0) return screen.trimEnd()
        val from = if (cmdAt in 0 until doneAt) cmdAt + 1 else 0
        val body = lines.subList(from, doneAt)
            .filterNot {
                val trimmed = it.trim()
                trimmed == doneMarker || trimmed.endsWith("echo $doneMarker") || it.contains(exitMarker)
            }
            .joinToString("\n")
            .trimEnd()
        val exitLine = lines.take(doneAt).lastOrNull { it.contains(exitMarker) }.orEmpty()
        val numericExit = Regex(Regex.escape(exitMarker) + "(\\d+)\\s*$").find(exitLine)?.groupValues?.get(1)
        val exit = when {
            numericExit != null -> numericExit
            exitLine.contains(exitMarker + "True") -> "0"
            exitLine.contains(exitMarker + "False") -> "1"
            else -> ""
        }
        val exitNote = if (exit.isEmpty()) "exit code unknown (shell did not expand it)" else "exit code $exit"
        return if (body.isEmpty()) "($exitNote)" else body + "\n($exitNote)"
    }
}
