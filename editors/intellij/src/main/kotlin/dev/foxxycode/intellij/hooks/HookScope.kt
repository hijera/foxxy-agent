package dev.foxxycode.intellij.hooks

import com.intellij.openapi.util.SystemInfo
import java.nio.file.Files
import java.nio.file.Path

/** Limits a user-scope hook to sessions owned by this IDE project. */
object HookScope {
    fun owns(projectBase: String?, cwd: String?): Boolean {
        if (projectBase.isNullOrBlank() || cwd.isNullOrBlank()) return false
        return try {
            val base = canonical(Path.of(projectBase))
            val session = canonical(Path.of(cwd))
            if (SystemInfo.isWindows || SystemInfo.isMac) {
                val baseText = base.toString().lowercase()
                val sessionText = session.toString().lowercase()
                val prefix = if (baseText.endsWith(base.fileSystem.separator)) baseText else baseText + base.fileSystem.separator
                sessionText == baseText || sessionText.startsWith(prefix)
            } else {
                session.startsWith(base)
            }
        } catch (_: Exception) {
            false
        }
    }

    private fun canonical(path: Path): Path {
        val absolute = path.toAbsolutePath().normalize()
        return if (Files.exists(absolute)) absolute.toRealPath() else absolute
    }
}
