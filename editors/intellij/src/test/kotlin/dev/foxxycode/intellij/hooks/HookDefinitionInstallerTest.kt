package dev.foxxycode.intellij.hooks

import com.google.gson.JsonParser
import java.io.File
import java.nio.file.Files
import java.nio.file.attribute.PosixFilePermissions
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HookDefinitionInstallerTest {
    @Test
    fun replacesTokenWithoutWritingToTheOldFile() {
        val home = createTempDir()
        val file = home.toPath().resolve(".foxxycode-hook-one.token")
        Files.writeString(file, "old")
        val old = Files.createLink(home.toPath().resolve("previous"), file)
        val posix = Files.getFileStore(file).supportsFileAttributeView("posix")
        if (posix) Files.setPosixFilePermissions(file, PosixFilePermissions.fromString("rw-r--r--"))
        install(home, "one")
        assertEquals("old", Files.readString(old))
        assertEquals("token-one", Files.readString(file))
        if (posix) assertEquals("rw-------", PosixFilePermissions.toString(Files.getPosixFilePermissions(file)))
    }

    @Test
    fun preservesEditsDuringProbeAndReplacedRegistrations() {
        val home = createTempDir()
        install(home, "one")
        val file = File(home, "hooks.json")
        install(home, "two") { _, _, _ ->
            val root = JsonParser.parseString(file.readText()).asJsonObject
            root.addProperty("userEdit", "preserved")
            file.writeText(root.toString().replace(":1/one", ":1/replacement"))
            false
        }
        assertTrue(file.readText().contains("preserved"))
        assertTrue(file.readText().contains(":1/replacement"))
        assertTrue(File(home, ".foxxycode-hook-one.token").exists())
    }

    @Test
    fun `install preserves user hooks and is idempotent`() {
        val home = createTempDir()
        File(home, "hooks.json").writeText("""{"hooks":{"PreToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"mine"}]}]},"other":true}""")
        install(home, "one")
        install(home, "one")
        val root = JsonParser.parseString(File(home, "hooks.json").readText()).asJsonObject
        assertTrue(root.get("other").asBoolean)
        assertEquals(1, root.getAsJsonObject("hooks").getAsJsonArray("PreToolUse").size())
        assertEquals(1, root.getAsJsonObject("hooks").getAsJsonArray("ToolExecute").size())
        val terminalHook = root.getAsJsonObject("hooks").getAsJsonArray("ToolExecute")[0].asJsonObject
        assertEquals("write|edit|apply_patch|run_command|read|mkdir|rm|mv|touch", terminalHook.get("matcher").asString)
        assertTrue(terminalHook.getAsJsonArray("hooks")[0].asJsonObject.get("failClosed").asBoolean)
        assertFalse(terminalHook.getAsJsonArray("hooks")[0].asJsonObject.has("async"))
        assertEquals(1, root.getAsJsonObject("hooks").getAsJsonArray("FirstPrompt").size())
        assertFalse(File(home, ".foxxycode-hooks.lock").exists())
    }

    @Test
    fun `invalid user json is left untouched`() {
        val home = createTempDir()
        val file = File(home, "hooks.json")
        file.writeText("{broken")
        org.junit.Assert.assertThrows(Exception::class.java) { install(home, "one") }
        assertEquals("{broken", file.readText())
    }

    @Test
    fun `remove deletes only the calling IDE instance`() {
        val home = createTempDir()
        install(home, "one")
        install(home, "two")
        HookDefinitionInstaller.remove(home, "one")
        val text = File(home, "hooks.json").readText()
        assertFalse(text.contains("--foxxycode-hook=one"))
        assertFalse(text.contains("token-two"))
        assertTrue(File(home, ".foxxycode-hook-two.token").readText() == "token-two")
        HookDefinitionInstaller.remove(home, "two")
        assertFalse(File(home, "hooks.json").readText().contains("ToolExecute"))
    }

    @Test
    fun `install prunes the handlers of instances that died without a dispose`() {
        val home = createTempDir()
        install(home, "one")
        // A second window (or a restarted IDE) installs; "one" no longer serves.
        install(home, "two") { url, _, _ -> !url.endsWith("/one") }
        val text = File(home, "hooks.json").readText()
        // The marker text is escaped by the pretty printer ("=" is \u003d), so the
        // assertions key on the endpoint url, which is what the prune probes too.
        assertFalse(text.contains(":1/one"))
        assertTrue(text, text.contains(":1/two"))
    }

    @Test
    fun `install keeps the handlers of a live sibling instance`() {
        val home = createTempDir()
        install(home, "one")
        install(home, "two") { _, _, _ -> true }
        val text = File(home, "hooks.json").readText()
        assertTrue(text, text.contains(":1/one"))
        assertTrue(text, text.contains(":1/two"))
    }

    @Test
    fun slowSiblingSurvivesAndTrackingCanRunAlone() {
        val home = createTempDir()
        install(home, "one")
        install(home, "two") { _, _, _ -> null }
        val file = File(home, "hooks.json")
        assertTrue(file.readText().contains(":1/one"))
        HookDefinitionInstaller.remove(home, "one")
        HookDefinitionInstaller.install(home, "two", File("java"), File("plugin.jar"), "http://127.0.0.1:1/two", "token-two",
            tools = "", firstPrompt = true)
        assertFalse(file.readText().contains("ToolExecute"))
        assertTrue(file.readText().contains("FirstPrompt"))
        HookDefinitionInstaller.install(home, "two", File("java"), File("plugin.jar"), "http://127.0.0.1:1/two", "token-two",
            tools = "", firstPrompt = false)
        assertFalse(file.readText().contains("FirstPrompt"))
        assertFalse(File(home, ".foxxycode-hook-two.token").exists())
    }

    private fun install(home: File, id: String, isAlive: (String, String, String) -> Boolean? = { _, _, _ -> true }) =
        HookDefinitionInstaller.install(home, id, File("java"), File("plugin.jar"), "http://127.0.0.1:1/$id", "token-$id", isAlive,
            tools = "write|edit|apply_patch|run_command|read|mkdir|rm|mv|touch", firstPrompt = true)

    private fun createTempDir(): File = Files.createTempDirectory("foxxycode-hooks-test").toFile()
}
