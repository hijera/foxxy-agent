package dev.foxxycode.intellij.terminal

internal object TerminalCommandTiming {
    const val MAX_DELEGATED_COMMAND_SECONDS = 50
    const val TERMINAL_WINDOW_SLACK_MS = 3000L

    fun waitMs(timeoutSeconds: Int, hook: Boolean, deadline: Long, now: Long): Long? {
        // Native foreground commands default to 30s and are adopted into the
        // managed background pool. The terminal has no equivalent adoption, so
        // only an explicitly bounded command is eligible for delegation.
        if (timeoutSeconds <= 0 || timeoutSeconds > MAX_DELEGATED_COMMAND_SECONDS) return null
        val waitMs = timeoutSeconds * 1000L
        if (deadline > 0) {
            val remaining = deadline - now - TERMINAL_WINDOW_SLACK_MS
            if (remaining <= 0 || (hook && remaining < waitMs) || (!hook && now + waitMs + TERMINAL_WINDOW_SLACK_MS > deadline)) return null
        }
        return waitMs
    }
}
