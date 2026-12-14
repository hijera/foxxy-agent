package dev.foxxycode.intellij.editor

import com.google.gson.JsonArray
import com.google.gson.JsonObject
import org.junit.Assert.assertTrue
import org.junit.Test

class EditorStatePayloadBudgetTest {
    @Test
    fun `multi byte buffers are trimmed to the encoded request budget`() {
        val payload = JsonObject().apply {
            addProperty("workspace", "/ws")
            add("buffers", JsonArray().apply {
                repeat(5) { index ->
                    add(JsonObject().apply {
                        addProperty("path", "/ws/$index.txt")
                        addProperty("text", "€".repeat(8192))
                    })
                }
            })
        }
        trimEditorStateToBudget(payload)
        assertTrue(payload.toString().toByteArray(Charsets.UTF_8).size <= MAX_EDITOR_STATE_BODY_BYTES)
        assertTrue(payload.getAsJsonArray("buffers").size() < 5)
    }
}
