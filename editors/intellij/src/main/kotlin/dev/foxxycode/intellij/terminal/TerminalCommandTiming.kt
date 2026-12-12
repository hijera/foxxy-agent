package dev.foxxycode.intellij.terminal

internal object TerminalCommandTiming {
    const val MAX_DELEGATED_COMMAND_SECONDS = 50
    const val TERMINAL_WINDOW_SLACK_MS = 3000L

    fun waitMs(timeoutSeconds: Int, hook: Boolean, deadline: Long, now: Long): Long? {
        if (timeoutSeconds > MAX_DELEGATED_COMMAND_SECONDS) return null
        val waitMs = (if (timeoutSeconds > 0) timeoutSeconds else MAX_DELEGATED_COMMAND_SECONDS) * 1000L
        if (!hook && deadline > 0 && now + waitMs + TERMINAL_WINDOW_SLACK_MS > deadline) return null
        return waitMs
    }
}
