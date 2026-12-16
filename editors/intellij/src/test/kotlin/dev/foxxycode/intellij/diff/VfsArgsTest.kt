package dev.foxxycode.intellij.diff

import com.google.gson.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class VfsArgsTest {
    @Test
    fun windowsPathsWithAmbiguousRootsStayNative() {
        for (path in listOf("/notes.txt", "\\notes.txt", "C:notes.txt")) {
            for (key in listOf("path", "src", "dst", "cwd")) {
                val args = JsonObject().apply { addProperty(key, path) }
                assertEquals("$key=$path", true, VfsArgs.needsNativeWindowsPath(args))
            }
        }
        for (path in listOf("notes.txt", "dir/notes.txt", "C:\\project\\notes.txt", "D:/notes.txt")) {
            assertEquals(path, false, VfsArgs.needsNativeWindowsPath(JsonObject().apply { addProperty("path", path) }))
        }
    }

    @Test
    fun rejectsStringRecursion() {
        val args = JsonObject().apply { addProperty("recursive", "true") }
        assertThrows(IllegalArgumentException::class.java) { VfsArgs.boolean(args, "recursive", false) }
        args.addProperty("recursive", true)
        assertEquals(true, VfsArgs.boolean(args, "recursive", false))
    }

    @Test
    fun rejectsNonStringPaths() {
        val args = JsonObject().apply { addProperty("path", 123) }
        assertThrows(IllegalArgumentException::class.java) { VfsArgs.required(args, "path", "rm") }
    }

    @Test
    fun unlinkWindowsJunctionPreservesTarget() {
        org.junit.Assume.assumeTrue(com.intellij.openapi.util.SystemInfo.isWindows)
        val root = java.nio.file.Files.createTempDirectory("foxxy-junction")
        val target = java.nio.file.Files.createDirectory(root.resolve("target"))
        val marker = java.nio.file.Files.writeString(target.resolve("marker"), "keep")
        val link = root.resolve("link")
        try {
            val process = ProcessBuilder("cmd.exe", "/d", "/c", "mklink", "/J", "link", "target")
                .directory(root.toFile()).start()
            assertEquals(0, process.waitFor())
            assertEquals(false, unlinkIfLink(target))
            assertEquals(true, unlinkIfLink(link))
            assertEquals("keep", java.nio.file.Files.readString(marker))
        } finally {
            java.nio.file.Files.deleteIfExists(link)
            java.nio.file.Files.deleteIfExists(marker)
            java.nio.file.Files.deleteIfExists(target)
            java.nio.file.Files.deleteIfExists(root)
        }
    }


    @Test
    fun `required path cannot silently become the workspace root`() {
        val args = JsonObject().apply { addProperty("path", " ") }
        assertThrows(IllegalArgumentException::class.java) { VfsArgs.required(args, "path", "rm") }
        args.addProperty("path", "src/file.txt")
        assertEquals("src/file.txt", VfsArgs.required(args, "path", "rm"))
    }
}
