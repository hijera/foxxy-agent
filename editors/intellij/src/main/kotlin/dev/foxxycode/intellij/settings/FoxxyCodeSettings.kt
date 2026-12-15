package dev.foxxycode.intellij.settings

import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.components.PersistentStateComponent
import com.intellij.openapi.components.State
import com.intellij.openapi.components.Storage

/**
 * Application-wide FoxxyCode plugin settings, persisted in foxxycode.xml.
 *
 * The foxxycode binary is bundled with the plugin and resolved automatically;
 * [State.binaryPath] is an optional override for development/custom builds.
 *
 * Registered as an applicationService in plugin.xml (kept annotation-free for 212 compatibility).
 */
@State(name = "FoxxyCodeSettings", storages = [Storage("foxxycode.xml")])
class FoxxyCodeSettings : PersistentStateComponent<FoxxyCodeSettings.State> {

    class State {
        var binaryPath: String = ""
        var host: String = "127.0.0.1"
        var fixedPort: Int = 0
        var foxxycodeHome: String = ""
        var extraArgs: String = ""
        var firstRunCompleted: Boolean = false
        var followIdeTheme: Boolean = true
        var stopOnTabClose: Boolean = false

        // When true, agent file edits are applied without prompting: the plugin auto-accepts
        // each proposed edit and shows the resulting diff inline (with a Revert affordance).
        // When false, each edit is shown inline in the editor with Accept/Reject.
        var autoApproveEdits: Boolean = false

        // Show native inline diffs in the editor when the agent edits files.
        var nativeDiffs: Boolean = true

        // Execute the agent's file writes (write/edit/apply_patch) through the editor's
        // document model - buffers, undo stack, save policy - instead of the agent writing
        // the file behind it. See docs/features/ide-tool-delegation.md.
        var ideToolExecution: Boolean = true

        // Per-tool switches for the delegated execution (each off means the agent runs
        // that tool itself). The document-model writes above are the master switch.
        // Terminal interception is beta and opt-in.
        var ideExecTerminal: Boolean = false
        var ideExecRead: Boolean = true
        var ideExecPlanWrite: Boolean = true
        var ideExecMkdir: Boolean = true
        var ideExecRm: Boolean = true
        var ideExecMv: Boolean = true
        var ideExecTouch: Boolean = true

        // Report which files are open (open tabs + active file) to the agent each turn.
        var trackOpenFiles: Boolean = true

        // Report open terminals + their recent output to the agent each turn (and for @terminal).
        var trackTerminals: Boolean = true

        // Forbid the model from leaving plan mode itself: passes -plan-no-self-run to the
        // backend, which hides plan_exit and refuses tools outside the plan allowlist.
        var planNoSelfRun: Boolean = true
    }

    private var myState = State()

    override fun getState(): State = myState

    override fun loadState(state: State) {
        myState = state
    }

    companion object {
        fun getInstance(): FoxxyCodeSettings =
            ApplicationManager.getApplication().getService(FoxxyCodeSettings::class.java)

        /**
         * The `?handles=` value of the plugin's IDE event stream: every tool the
         * switches currently let the plugin execute, in the order the feature docs
         * list them. Empty when execution is off entirely, so the subscription
         * declares no tools and the agent offers nothing. The executor re-checks
         * the switches per call, so a mid-session toggle costs a round trip at
         * most until the stream reconnects.
         */
        fun delegatedHandles(state: State): String = enabledTools(state, false).joinToString(",")

        fun coddyMatcher(state: State): String = enabledTools(state, true).joinToString("|")

        private fun enabledTools(state: State, coddy: Boolean): List<String> {
            if (!state.ideToolExecution) return emptyList()
            val on = mutableListOf("write", "edit", "apply_patch")
            // Only Coddy hooks intercept commands. FoxxyCode owns process timeouts.
            if (coddy && state.ideExecTerminal) on.add("run_command")
            if (state.ideExecRead) on.add("read")
            if (!coddy && state.ideExecPlanWrite) on.add("plan_write")
            if (state.ideExecMkdir) on.add("mkdir")
            if (state.ideExecRm) on.add("rm")
            if (state.ideExecMv) on.add("mv")
            if (state.ideExecTouch) on.add("touch")
            return on
        }
    }
}
