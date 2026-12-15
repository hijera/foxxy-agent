package dev.foxxycode.intellij.settings

import java.util.Locale
import java.util.ResourceBundle
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class TerminalInterceptionSettingTest {
    @Test
    fun `terminal interception is opt in and never advertised over SSE`() {
        val state = FoxxyCodeSettings.State()
        assertFalse(state.ideExecTerminal)
        assertFalse(FoxxyCodeSettings.delegatedHandles(state).split(',').contains("run_command"))

        assertFalse(FoxxyCodeSettings.coddyMatcher(state).contains("run_command"))
        state.ideExecTerminal = true
        state.ideExecRm = false
        assertEquals("write|edit|apply_patch|run_command|read|mkdir|mv|touch", FoxxyCodeSettings.coddyMatcher(state))
        state.ideToolExecution = false
        assertEquals("", FoxxyCodeSettings.coddyMatcher(state))
        assertFalse(FoxxyCodeSettings.delegatedHandles(state).split(',').contains("run_command"))
    }

    @Test
    fun `russian setting names the terminal interception beta`() {
        val bundle = ResourceBundle.getBundle("messages.FoxxyCodeBundle", Locale.forLanguageTag("ru"))
        assertEquals("Перехват терминала (только Coddy, бета версия)", bundle.getString("settings.checkbox.ideExecTerminal"))
    }
}
