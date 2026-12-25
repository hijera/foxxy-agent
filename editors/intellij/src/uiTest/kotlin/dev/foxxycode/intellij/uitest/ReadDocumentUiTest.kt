package dev.foxxycode.intellij.uitest

import com.intellij.remoterobot.RemoteRobot
import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File

/** Exercise the shared ToolExecute handler in a real IDE without a model or a network provider. */
class ReadDocumentUiTest {
    private val robot = RemoteRobot(System.getProperty("robot-server.url", "http://127.0.0.1:8580"))

    @Test
    fun onlyUnsavedDocumentsOverrideDiskReads() {
        IdeControl.waitForProject(robot)
        val root = robot.callJs<String>("${IdeControl.PROJECT}.getBasePath();", true)
        val file = File.createTempFile("read-test-", ".txt", File(root))
        val document = """
            var project = ${IdeControl.PROJECT};
            var path = project.getBasePath() + '/${file.name}';
            var vf = com.intellij.openapi.vfs.LocalFileSystem.getInstance().refreshAndFindFileByPath(path);
            var manager = com.intellij.openapi.fileEditor.FileDocumentManager.getInstance();
            var doc = manager.getDocument(vf);
        """.trimIndent()
        // The robot's default EDT call uses ANY modality, where refreshing
        // the VFS or changing a document violates the IDE's transaction guard.
        fun withDocument(action: String) {
            robot.runJs(
                """
                com.intellij.openapi.application.ApplicationManager.getApplication().invokeAndWait(
                    new java.lang.Runnable({run: function() {
                        $document
                        $action
                    }}), com.intellij.openapi.application.ModalityState.NON_MODAL);
                """.trimIndent(), false,
            )
        }
        try {
            file.writeText("first")
            withDocument("if (doc == null) throw new Error('Document unavailable');")
            assertEquals("first", robot.callJs<String>("$document doc.getText();", true))
            file.writeText("later")
            assertEquals("clean documents must defer to the native reader", "{}", read(file.name))

            withDocument(
                """
                com.intellij.openapi.command.WriteCommandAction.runWriteCommandAction(project,
                    new java.lang.Runnable({run: function() { doc.setText('unsaved'); }}));
                """.trimIndent(),
            )
            assertEquals("unsaved", read(file.name))
            assertEquals("later", file.readText())
        } finally {
            withDocument("if (doc != null && manager.isDocumentUnsaved(doc)) manager.reloadFromDisk(doc);")
            file.delete()
        }
    }

    // executeHook waits for the EDT, so invoke it on the robot's background thread.
    private fun read(name: String): String = robot.callJs(
        """
        var project = ${IdeControl.PROJECT};
        var loader = com.intellij.ide.plugins.PluginManagerCore.getPlugin(com.intellij.openapi.extensions.PluginId.getId('dev.foxxycode.intellij')).getPluginClassLoader();
        var executor = loader.loadClass('dev.foxxycode.intellij.diff.FoxxyCodeToolExecutor').getConstructors()[0].newInstance(project);
        var json = loader.loadClass('com.google.gson.JsonObject').getConstructor();
        var payload = json.newInstance();
        payload.addProperty('tool_name', 'read');
        var input = json.newInstance();
        input.addProperty('path', '$name');
        payload.add('tool_input', input);
        var result = executor.executeHook(payload);
        var output = result.getAsJsonObject('hookSpecificOutput');
        output == null ? result.toString() : output.get('toolResult').getAsString();
        """.trimIndent(), false,
    )
}
