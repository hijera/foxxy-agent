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
        val widget: Component = try {
            createWidget(project, command, workDir)
        } catch (t: Throwable) {
            log.debug("terminal widget unavailable: $t")
            return Result(handled = false)
        }
        Thread.sleep(SHELL_STARTUP_MS)
        return runWidget(widget, command, timeoutMs, deadlineMs)
    }

    internal fun runWidget(widget: Component, command: String, timeoutMs: Long, deadlineMs: Long = 0): Result {
        if (deadlineMs > 0 && System.currentTimeMillis() >= deadlineMs) {
            return Result(handled = true, error = "command was not submitted: the IDE execution deadline expired")
        }
        val suffix = UUID.randomUUID().toString().replace("-", "")
        val doneMarker = "FOXXYCODE_DONE_$suffix"
        val exitMarker = "FOXXYCODE_EXIT_${suffix}_"
        var submitted = false
        try {
            if (deadlineMs > 0 && System.currentTimeMillis() >= deadlineMs) {
                return Result(handled = true, error = "command was not submitted: the IDE execution deadline expired")
            }
            typeInto(widget, command)
            submitted = true
            if (deadlineMs > 0 && System.currentTimeMillis() >= deadlineMs) {
                return Result(handled = true, error = "command was submitted but its completion markers were not sent; check the terminal before retrying")
            }
            typeInto(widget, "echo $exitMarker" + "$?")
            typeInto(widget, "echo $doneMarker")
        } catch (t: Throwable) {
            log.debug("terminal command send failed: $t")
            return if (submitted) {
                Result(handled = true, error = "command was submitted to the IDE terminal but its completion marker failed; check the terminal before retrying")
            } else {
                Result(handled = false)
            }
        }
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            val screen = readScreen(widget)
            if (TerminalCommandOutput.completed(screen, doneMarker)) {
                return Result(handled = true, output = TerminalCommandOutput.extract(screen, command, doneMarker, exitMarker))
            }
            Thread.sleep(POLL_MS)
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

    private fun typeInto(widget: Component, line: String) {
        widget.javaClass.getMethod("executeCommand", String::class.java).invoke(widget, line)
    }

    private fun readScreen(widget: Component): String {
        return try {
            val buffer = widget.javaClass.getMethod("getTerminalTextBuffer").invoke(widget) ?: return ""
            buffer.javaClass.getMethod("getScreenLines").invoke(buffer) as? String ?: ""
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
