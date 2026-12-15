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

        state.ideExecTerminal = true
        assertFalse(FoxxyCodeSettings.delegatedHandles(state).split(',').contains("run_command"))
    }

    @Test
    fun `russian setting names the terminal interception beta`() {
        val bundle = ResourceBundle.getBundle("messages.FoxxyCodeBundle", Locale.forLanguageTag("ru"))
        assertEquals("Перехват терминала (только Coddy, бета версия)", bundle.getString("settings.checkbox.ideExecTerminal"))
    }
}
