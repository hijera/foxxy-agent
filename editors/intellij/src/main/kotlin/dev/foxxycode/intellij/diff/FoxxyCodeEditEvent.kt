package dev.foxxycode.intellij.diff

/**
 * One `edit_proposed` / `edit_applied` / `open_file` / `reveal_file` / `tool_execute` event from
 * the foxxycode `GET /foxxycode/ide/events` SSE stream.
 * Mirrors the Go `ideEvent` struct in external/httpserver/ideevents.go.
 */
data class FoxxyCodeEditEvent(
    val type: String,        // "edit_proposed" | "edit_applied" | "open_file" | "reveal_file" | "open_diff" | "tool_execute"
    val toolCallId: String,
    val sessionId: String,
    val path: String,        // absolute path
    val before: String,
    val after: String,
    // Set on tool_execute only: the effective tool call after PreToolUse rewrites,
    // and the token its POST /foxxycode/ide/tool-result answer must echo.
    val tool: String = "",
    val args: String = "",
    val nonce: String = "",
    // Epoch ms when the agent stops waiting and records an unknown outcome (0 =
    // no deadline). A client that starts work after it risks repeating an already
    // dispatched call, so an expired call must not run at all.
    val deadline: Long = 0,
    // The session workspace the call runs in: a Coddy ToolExecute payload carries
    // it, and so does a native `tool_execute` event (the backend puts the
    // session's cwd there). Relative paths resolve against it.
    val hook: Boolean = false,
    val cwd: String = "",
) {
    val isProposed: Boolean get() = type == "edit_proposed"
    val isApplied: Boolean get() = type == "edit_applied"

    /**
     * User asked to open a file in the editor ("Show in IDE" on a plan card).
     * Unlike the edit events this is user-initiated and points at the session
     * bundle, i.e. outside the project — handlers must not apply the
     * in-project / native-diff filters to it.
     */
    val isOpenFile: Boolean get() = type == "open_file"

    /**
     * User exported a session transcript and the document is on disk. It is a
     * PDF / DOCX / HTML / JSON download, not source to edit, so it belongs in
     * the OS file manager rather than an editor tab.
     */
    val isRevealFile: Boolean get() = type == "reveal_file"

    /**
     * The agent offers this tool call for execution through the IDE. The
     * answer travels back as POST /foxxycode/ide/tool-result (see
     * FoxxyCodeToolExecutor); until it arrives the agent writes nothing.
     */
    val isToolExecute: Boolean get() = type == "tool_execute"

    /** Coddy has no IDE event stream. Only a saved hook edit needs a local review. */
    internal fun hookReview(handled: Boolean, error: String?): FoxxyCodeEditEvent? {
        if (!hook || !isToolExecute || !handled || error != null || path.isBlank()) return null
        if (tool != "write" && tool != "edit" && tool != "apply_patch") return null
        if (editorReviewText(before) == editorReviewText(after)) return null
        return FoxxyCodeEditEvent("edit_applied", toolCallId, sessionId, path, before, after)
    }
}
