package dev.foxxycode.intellij.terminal

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TerminalCommandTimingTest {
    @Test
    fun `only an explicitly bounded command delegates`() {
        assertNull(TerminalCommandTiming.waitMs(0, hook = true, deadline = 0, now = 1_000))
        assertNull(TerminalCommandTiming.waitMs(50, hook = true, deadline = 1_000, now = 2_000))
        assertEquals(50_000L, TerminalCommandTiming.waitMs(50, hook = true, deadline = 60_000, now = 1_000))
        assertNull(TerminalCommandTiming.waitMs(51, hook = true, deadline = 0, now = 1_000))
    }

    @Test
    fun `native delegation leaves time to answer before the fallback deadline`() {
        assertEquals(5_000L, TerminalCommandTiming.waitMs(5, hook = false, deadline = 20_000, now = 10_000))
        assertNull(TerminalCommandTiming.waitMs(20, hook = false, deadline = 20_000, now = 10_000))
        assertNull(TerminalCommandTiming.waitMs(50, hook = false, deadline = 20_000, now = 10_000))
    }
}
