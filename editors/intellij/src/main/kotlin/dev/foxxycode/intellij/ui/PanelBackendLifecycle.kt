package dev.foxxycode.intellij.ui

/** Tracks visibility transitions on the EDT; hiding a tool window does not dispose its content. */
internal class PanelBackendLifecycle(
    private val shouldStop: () -> Boolean,
    private val start: () -> Unit,
    private val stop: () -> Unit,
    private val confirm: (restart: Boolean, current: () -> Boolean, reply: (Boolean) -> Unit) -> Unit,
) {
    // The panel starts its backend when constructed, before the first visibility notification.
    private var visible = true
    private var stopped = false
    private var disposed = false
    private var pending: Any? = null

    fun restart(action: () -> Unit) {
        if (visible && !disposed && pending == null) request(true, action)
    }

    private fun request(restart: Boolean, action: () -> Unit = stop) {
        val ticket = Any()
        pending = ticket
        confirm(restart, { pending === ticket }) { accepted ->
            if (pending === ticket) {
                pending = null
                if (accepted) {
                    if (!restart) stopped = true
                    action()
                }
            }
        }
    }

    fun visibilityChanged(visible: Boolean) {
        if (disposed || this.visible == visible) return
        this.visible = visible
        // A probe or a modal dialog can outlive the visibility change that started it.
        pending = null
        if (!visible && shouldStop()) {
            request(false)
        } else if (visible && stopped) {
            stopped = false
            start()
        }
    }

    fun dispose() {
        if (disposed) return
        disposed = true
        // A hidden panel already asked, possibly with a decision to keep working.
        if (visible) {
            pending = null
            if (shouldStop()) request(false)
        }
    }
}
