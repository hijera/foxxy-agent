package dev.foxxycode.intellij.editor

import com.google.gson.JsonArray
import com.google.gson.JsonObject
import org.junit.Assert.assertTrue
import org.junit.Test

class EditorStatePayloadBudgetTest {
    @Test
    fun restrictToRealSessionFiles() {
        val dir = java.nio.file.Files.createTempDirectory("editor-context").toFile()
        try {
            val root = dir.resolve("project").apply { mkdir() }.toPath().toRealPath()
            val outside = dir.resolve("outside").apply { writeText("private") }
            val inside = root.resolve("inside").toFile().apply { writeText("ok") }
            assertTrue(scopedEditorFile(root, inside.path))
            assertTrue(!scopedEditorFile(root, outside.path))
            assertTrue(!scopedEditorFile(root, root.resolve("missing").toString()))
            val link = runCatching { java.nio.file.Files.createSymbolicLink(root.resolve("link"), outside.toPath()) }.getOrNull()
            if (link != null) assertTrue(!scopedEditorFile(root, link.toString()))
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test
    fun truncatedTextRetainsItsUtf8Size() {
        val item = bufferPayload("doc", "€".repeat(3000), true)
        assertTrue(item.get("originalBytes").asInt == 9000)
        assertTrue(item.get("text").asString == "€".repeat(2730))
    }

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
