package dev.foxxycode.intellij.uitest

import com.google.gson.JsonParser
import com.intellij.remoterobot.RemoteRobot
import com.intellij.remoterobot.utils.waitFor
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import dev.foxxycode.intellij.uitest.fixtures.FoxxyCodeToolWindowFixture
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.net.InetSocketAddress
import java.time.Duration

/** Run both runIdeForUiTests and uiTest with -PuiEmptyProfile. Only the provider is simulated. */
class EmptyProfileUiTest {
    private val robot = RemoteRobot(System.getProperty("robot-server.url"))
    private val model = "qwen3.6-35b-a3b"
    private val key = "uitest-neuraldeep-fake"

    @Test
    fun firstProviderWorksImmediatelyAndAfterRestart() {
        IdeControl.waitForProject(robot)
        val base = robot.callJs<String>("String(java.lang.System.getenv('FOXXYCODE_NEURALDEEP_BASE_URL'))")
        assertEquals("Start the sandbox with -PuiEmptyProfile", "http://127.0.0.1:8582/v1", base)
        val home = File(robot.callJs<String>("String(java.lang.System.getenv('FOXXYCODE_HOME'))"))
        val config = File(home, "config.yaml")
        assertTrue("Expected a fresh sandbox home", home.isDirectory && home.name.startsWith("uitest-first-home-"))
        assertFalse("Restart the sandbox for each first-run test", config.exists())

        val hub = HttpServer.create(InetSocketAddress("127.0.0.1", 8582), 0)
        hub.createContext("/v1/") { exchange -> exchange.use { serve(it) } }
        hub.start()
        try {
            openFirstRun()
            CefChat.connectWithRetry().use { chat ->
                chat.awaitElement("provider-card-neuraldeep")
                chat.click("[data-testid=provider-card-neuraldeep]")
                chat.awaitElement("provider-neuraldeep-domain")
                chat.click("[data-testid=provider-api-key]")
                chat.insertText(key)
                chat.awaitElement("provider-test")
                chat.click("[data-testid=provider-test]")
                chat.awaitElement("provider-test-ok")
                chat.click("[data-testid=provider-save]")
                waitFor(Duration.ofSeconds(30), Duration.ofMillis(250), "onboarding to finish") {
                    config.isFile && chat.eval("!document.querySelector('[data-testid=provider-picker-dialog]')") == "true"
                }
                assertTrue("NeuralDeep model was not saved", config.readText().contains("neuraldeep/$model"))
                chat.sendProbe("first")
                chat.eval("window.beforeRestart = true")
            }

            val panel = FoxxyCodeToolWindowFixture.find(robot)
            panel.toolbarButton(FoxxyCodeToolWindowFixture.ICON_RESTART).click()
            waitFor(Duration.ofSeconds(60), Duration.ofSeconds(1), "a new document after server restart") {
                // The old document can still answer CDP while the new server starts.
                try {
                    CefChat.connect().use {
                        it.eval("!window.beforeRestart && !!document.querySelector('#composer')") == "true"
                    }
                } catch (_: Exception) {
                    false // JCEF destroyed the old execution context during navigation.
                }
            }
            CefChat.connectWithRetry().use { chat ->
                chat.waitForText("answer-first")
                assertFalse("Provider wizard reopened", chat.eval("!!document.querySelector('[data-testid=provider-picker-dialog]')") == "true")
                chat.sendProbe("second")
            }
        } finally {
            hub.stop(0)
        }
    }

    private fun openFirstRun() {
        IdeControl.bringIdeToFront(robot)
        // Synchronous activation blocks Remote Robot on the modal welcome dialog it must close.
        robot.runJs(
            """
            var tw = com.intellij.openapi.wm.ToolWindowManager.getInstance(${IdeControl.PROJECT}).getToolWindow('FoxxyCode');
            javax.swing.SwingUtilities.invokeLater(new java.lang.Runnable({run: function() { tw.activate(null); }}));
            """.trimIndent(),
            true,
        )
        waitFor(Duration.ofSeconds(30), Duration.ofMillis(250), "FoxxyCode welcome dialog") {
            IdeControl.listPopups(robot).any { it.contains("Welcome to FoxxyCode") }
        }
        IdeControl.dismissPopups(robot)
    }

    private fun CefChat.awaitElement(id: String) {
        waitFor(Duration.ofSeconds(30), Duration.ofMillis(250), id) {
            eval("!!document.querySelector('[data-testid=$id]:not(:disabled)')") == "true"
        }
    }

    private fun CefChat.sendProbe(label: String) {
        waitForText(model)
        click("#composer")
        insertText("probe-$label")
        pressKey("ENTER")
        waitForText("answer-$label")
    }

    private fun serve(exchange: HttpExchange) {
        if (exchange.requestHeaders.getFirst("Authorization") != "Bearer $key") {
            exchange.sendResponseHeaders(401, -1)
            return
        }
        val body = when (exchange.requestURI.path) {
            "/v1/models" -> """{"data":[{"id":"$model"}]}"""
            "/v1/chat/completions" -> {
                val request = JsonParser.parseReader(exchange.requestBody.reader()).asJsonObject
                val messages = request.getAsJsonArray("messages")
                if (request["model"].asString != model || !request["stream"].asBoolean) {
                    exchange.sendResponseHeaders(400, -1)
                    return
                }
                // The backend can append turn context after the user's message.
                val label = messages.reversed().firstNotNullOfOrNull { message ->
                    val row = message.asJsonObject
                    if (row["role"].asString != "user") null
                    else Regex("probe-(first|second)").find(row["content"].toString())?.groupValues?.get(1)
                } ?: "missing-probe"
                exchange.responseHeaders.set("Content-Type", "text/event-stream")
                """data: {"choices":[{"index":0,"delta":{"role":"assistant","content":"answer-$label"},"finish_reason":"stop"}]}""" +
                    "\n\ndata: [DONE]\n\n"
            }
            else -> {
                exchange.sendResponseHeaders(404, -1)
                return
            }
        }
        val bytes = body.toByteArray()
        exchange.sendResponseHeaders(200, bytes.size.toLong())
        exchange.responseBody.write(bytes)
    }
}
