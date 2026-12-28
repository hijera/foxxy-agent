package dev.foxxycode.intellij.diff

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Unit tests for the delegated-write decision. Platform-free, so it runs in the plain
 * JUnit4 `test` task.
 */
class ToolExecPlanTest {
    private val hookEdit = FoxxyCodeEditEvent(
        type = "tool_execute", toolCallId = "call", sessionId = "session",
        path = "/project/a.txt", before = "old", after = "new", tool = "edit",
        args = "{}", nonce = "request", hook = true,
    )

    @Test
    fun `successful Coddy file hooks produce the same review as a native applied edit`() {
        for (tool in listOf("edit", "write", "apply_patch")) {
            val request = hookEdit.copy(tool = tool, before = if (tool == "write") "" else "old")
            val review = request.hookReview(handled = true, error = null)
            assertEquals(
                FoxxyCodeEditEvent("edit_applied", "call", "session", request.path, request.before, "new"),
                review,
            )
        }
    }

    @Test
    fun `declined failed unrelated and unchanged calls never open a hook review`() {
        assertEquals(null, hookEdit.hookReview(handled = false, error = null))
        assertEquals(null, hookEdit.hookReview(handled = true, error = "save failed"))
        for (request in listOf(
            hookEdit.copy(hook = false),
            hookEdit.copy(tool = "read"),
            hookEdit.copy(path = ""),
            hookEdit.copy(before = "same\r\n", after = "same\n"),
        )) {
            assertEquals(null, request.hookReview(handled = true, error = null))
        }
    }

    @Test
    fun rollbackRequiresTheExactEditThatReachedSave() {
        assertTrue(ToolExecPlan.canRestore(10L, "new", 10L, "new"))
        assertTrue(!ToolExecPlan.canRestore(null, "new", 10L, "new"))
        assertTrue(!ToolExecPlan.canRestore(10L, "new", 11L, "new"))
        assertTrue(!ToolExecPlan.canRestore(10L, "new", 10L, "later"))
    }

    @Test
    fun `large escaped results send a small correlated error`() {
        val bytes = toolResultBody("call", "key", "handled", "\"".repeat(2100000), null)
        assertTrue(bytes.size < 1024)
        val reply = com.google.gson.JsonParser.parseString(bytes.decodeToString()).asJsonObject
        assertEquals("call", reply["toolCallId"].asString)
        assertEquals("key", reply["nonce"].asString)
        assertEquals("handled", reply["status"].asString)
        assertTrue(reply["error"].asString.contains("offset"))
        assertTrue(!reply.has("output"))
    }


    @Test
    fun `clean document matching before applies after`() {
        val d = ToolExecPlan.decide("p/a.txt", "old", "new", "old", documentDirty = false)
        assertEquals(ToolExecPlan.Action.APPLY, d.action)
    }

    @Test
    fun `dirty document is a conflict`() {
        val d = ToolExecPlan.decide("p/a.txt", "old", "new", "old", documentDirty = true)
        assertEquals(ToolExecPlan.Action.CONFLICT, d.action)
        assertTrue(d.message.contains("unsaved"))
    }

    @Test
    fun `buffer that no longer matches before is a conflict`() {
        val d = ToolExecPlan.decide("p/a.txt", "old", "new", "something else", documentDirty = false)
        assertEquals(ToolExecPlan.Action.CONFLICT, d.action)
        assertTrue(d.message.contains("re-read"))
    }

    @Test
    fun `line endings are not a difference`() {
        val d = ToolExecPlan.decide("p/a.txt", "old\r\nline\r\n", "new", "old\nline\n", documentDirty = false)
        assertEquals(ToolExecPlan.Action.APPLY, d.action)
    }

    @Test
    fun `a bom in the raw before is not a difference`() {
        // The agent's preview keeps the file's raw bytes (BOM included), while an
        // IDE document holds the decoded text; a BOM file must not read as
        // diverged on every delegated edit.
        val d = ToolExecPlan.decide("p/a.txt", "\uFEFFold\n", "new\n", "old\n", documentDirty = false)
        assertEquals(ToolExecPlan.Action.APPLY, d.action)
    }

    @Test
    fun `a bom file with a real divergence still conflicts`() {
        val d = ToolExecPlan.decide("p/a.txt", "\uFEFFold\n", "new\n", "different\n", documentDirty = false)
        assertEquals(ToolExecPlan.Action.CONFLICT, d.action)
    }

    @Test
    fun `missing file with empty before creates it`() {
        val d = ToolExecPlan.decide("p/new.txt", "", "body", null, documentDirty = false)
        assertEquals(ToolExecPlan.Action.CREATE, d.action)
    }

    @Test
    fun `missing file with content in before is a conflict`() {
        val d = ToolExecPlan.decide("p/a.txt", "old", "new", null, documentDirty = false)
        assertEquals(ToolExecPlan.Action.CONFLICT, d.action)
    }

    @Test
    fun `blank path is not handled`() {
        val d = ToolExecPlan.decide("", "old", "new", "old", documentDirty = false)
        assertEquals(ToolExecPlan.Action.NOT_HANDLED, d.action)
    }
}

/** Line slicing of a delegated read, mirroring the agent's sliceLines. */
class ReadSliceTest {

    @Test
    fun `whole text keeps its trailing newline`() {
        assertEquals("one\ntwo\n", ReadSlice.apply("one\ntwo\n", 0, 0))
    }

    @Test
    fun `offset and limit slice the lines`() {
        assertEquals("two\nthree", ReadSlice.apply("one\ntwo\nthree", 2, 2))
    }

    @Test
    fun `limit past the end keeps the trailing newline`() {
        assertEquals("two\nthree\n", ReadSlice.apply("one\ntwo\nthree\n", 2, 10))
    }

    @Test
    fun `offset past the end reports the agent's error`() {
        // The agent's own read tool fails with this message; a delegated read must
        // surface the same text, not an empty result the model reads as an empty file.
        val e = assertThrows(IllegalArgumentException::class.java) {
            ReadSlice.apply("one\ntwo", 5, 0)
        }
        assertEquals("offset 5 is beyond end of file (2 lines)", e.message)
    }

    @Test
    fun `an empty file without a window reads as empty`() {
        // The agent's read returns the content as-is when no window is asked for,
        // so an empty file is an empty result, not a past-EOF error.
        assertEquals("", ReadSlice.apply("", 0, 0))
        assertEquals("", ReadSlice.apply("", 1, 0))
    }

    @Test
    fun `an empty file with a window reports a past-eof error`() {
        val e = assertThrows(IllegalArgumentException::class.java) {
            ReadSlice.apply("", 2, 0)
        }
        assertEquals("offset 2 is beyond end of file (0 lines)", e.message)
        val windowed = assertThrows(IllegalArgumentException::class.java) {
            ReadSlice.apply("", 1, 5)
        }
        assertEquals("offset 1 is beyond end of file (0 lines)", windowed.message)
    }
}
