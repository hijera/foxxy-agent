package dev.foxxycode.intellij.settings

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WrappingHintTest {
    @Test
    fun `hint wraps whole words and stays passive`() {
        val hint = WrappingHint.create("Coddy applies edits through the editor document and undo")
        assertTrue(hint.lineWrap)
        assertTrue(hint.wrapStyleWord)
        assertFalse(hint.isEditable)
        assertFalse(hint.isFocusable)
    }

    @Test
    fun `preferred height follows the available width`() {
        val hint = WrappingHint.create(
            "Leave empty to use the bundled foxxycode, or select a full Coddy build. " +
                "Coddy file edits run through the IDE document and undo; the plugin also installs " +
                "its JCEF compatibility frontend with polyfills and legacy styles.",
        )
        val narrow = preferredHeight(hint, 220)
        val wide = preferredHeight(hint, 620)
        assertTrue("expected fewer lines at 620px than at 220px, got $narrow and $wide", narrow > wide)
    }

    private fun preferredHeight(hint: WrappingHint, width: Int): Int {
        hint.setSize(width, hint.preferredSize.height)
        return hint.preferredSize.height
    }
}
