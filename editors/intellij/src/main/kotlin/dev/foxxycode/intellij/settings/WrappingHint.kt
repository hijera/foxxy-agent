package dev.foxxycode.intellij.settings

import java.awt.Insets
import javax.swing.JTextArea
import javax.swing.UIManager

class WrappingHint private constructor(text: String) : JTextArea(text) {
    init {
        lineWrap = true
        wrapStyleWord = true
        isEditable = false
        isFocusable = false
        border = null
        margin = Insets(0, 0, 0, 0)
        background = UIManager.getColor("Panel.background")
        foreground = UIManager.getColor("Label.disabledForeground") ?: UIManager.getColor("Label.foreground")
        font = UIManager.getFont("Label.font")
        columns = 36
    }

    companion object {
        fun create(text: String): WrappingHint = WrappingHint(text)
    }
}
