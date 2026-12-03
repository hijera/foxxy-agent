package dev.foxxycode.intellij.ui

import com.intellij.ide.plugins.PluginManagerCore
import com.intellij.openapi.extensions.PluginId
import java.io.File

/** The Coddy frontend compatibility ZIP bundled into the plugin distribution. */
object CoddyFrontendExtension {
    private const val PLUGIN_ID = "dev.foxxycode.intellij"

    fun packagedFile(): File? = PluginManagerCore.getPlugin(PluginId.getId(PLUGIN_ID))
        ?.pluginPath
        ?.resolve("coddy-ui")
        ?.resolve("foxxycode-intellij.zip")
        ?.toFile()
        ?.takeIf { it.isFile }
}
