package dev.foxxycode.intellij.diff

import com.google.gson.JsonParser
import com.intellij.openapi.diagnostic.logger
import java.io.BufferedReader
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

/**
 * Reads the foxxycode `GET /foxxycode/ide/events` Server-Sent-Events stream on a background daemon
 * thread and delivers parsed [FoxxyCodeEditEvent]s to [onEvent]. Reconnects with backoff until
 * [stop] is called. Pure `HttpURLConnection` (no extra deps), matching FoxxyCodeProcessManager.
 *
 * [handles] names the tools this client can execute through the IDE (the `?handles=` query
 * parameter). The agent offers a call only while some subscriber declared it, but the
 * `tool_execute` event is delivered to only one capable client. If that client
 * answers `not_handled`, the agent runs the call locally.
 */
class FoxxyCodeIdeEventClient(
    private val baseUrl: String,
    private val handles: String = "write,edit,apply_patch,read,plan_write,mkdir,rm,mv,touch",
    private val workspace: String = "",
    val executorToken: String = "",
    private val onEvent: (FoxxyCodeEditEvent) -> Unit,
) {
    private val log = logger<FoxxyCodeIdeEventClient>()

    @Volatile
    private var running = false
    private var thread: Thread? = null
    private var connection: HttpURLConnection? = null

    fun start() {
        if (running) return
        running = true
        thread = Thread({ loop() }, "foxxycode-ide-events").apply {
            isDaemon = true
            start()
        }
    }

    fun stop() {
        running = false
        try {
            connection?.disconnect()
        } catch (_: Exception) {
        }
        thread?.interrupt()
        thread = null
    }

    private fun eventsUrl(): String {
        val base = if (baseUrl.endsWith("/")) baseUrl else "$baseUrl/"
        val params = mutableListOf<String>()
        if (handles.isNotBlank()) params.add("handles=" + URLEncoder.encode(handles.trim(), StandardCharsets.UTF_8.name()))
        if (workspace.isNotBlank()) params.add("workspace=" + URLEncoder.encode(workspace.trim(), StandardCharsets.UTF_8.name()))
        val suffix = if (params.isEmpty()) "" else "?" + params.joinToString("&")
        return base + "foxxycode/ide/events" + suffix
    }

    private fun loop() {
        while (running) {
            try {
                readStream()
            } catch (e: Exception) {
                if (running) log.debug("ide events stream ended: ${e.message}")
            }
            if (!running) break
            try {
                Thread.sleep(1500) // backoff before reconnecting
            } catch (_: InterruptedException) {
                break
            }
        }
    }

    private fun readStream() {
        val conn = URI.create(eventsUrl()).toURL().openConnection() as HttpURLConnection
        conn.instanceFollowRedirects = false
        if (executorToken.isNotEmpty() && handles.isNotBlank()) {
            conn.setRequestProperty("X-FoxxyCode-IDE-Token", executorToken)
        }
        conn.connectTimeout = 3000
        conn.readTimeout = 0 // stream stays open
        conn.requestMethod = "GET"
        conn.setRequestProperty("Accept", "text/event-stream")
        connection = conn

        BufferedReader(InputStreamReader(conn.inputStream, StandardCharsets.UTF_8)).use { reader ->
            // The event type is carried inside each JSON `data` payload, so `event:` lines are
            // ignored here and the type is read from the parsed object instead.
            val data = StringBuilder()
            while (running) {
                val line = reader.readLine() ?: break
                when {
                    line.startsWith(":") -> {
                        // comment / heartbeat — ignore
                    }
                    line.startsWith("data:") -> {
                        if (data.isNotEmpty()) data.append('\n')
                        data.append(line.removePrefix("data:").trim())
                    }
                    line.isEmpty() -> {
                        if (data.isNotEmpty()) dispatch(data.toString())
                        data.setLength(0)
                    }
                }
            }
        }
    }

    private fun dispatch(payload: String) {
        val ev = parse(payload) ?: return
        try {
            onEvent(ev)
        } catch (e: Exception) {
            log.warn("ide event handler failed", e)
        }
    }

    private fun parse(payload: String): FoxxyCodeEditEvent? {
        return try {
            val o = JsonParser.parseString(payload).asJsonObject
            fun str(key: String) = if (o.has(key) && !o.get(key).isJsonNull) o.get(key).asString else ""
            fun num(key: String) =
                if (o.has(key) && o.get(key).isJsonPrimitive) o.get(key).asLong else 0L
            val type = str("type")
            if (type.isEmpty()) return null
            FoxxyCodeEditEvent(
                type = type,
                toolCallId = str("toolCallId"),
                sessionId = str("sessionId"),
                path = str("path"),
                before = str("before"),
                after = str("after"),
                tool = str("tool"),
                args = str("args"),
                nonce = str("nonce"),
                deadline = num("deadline"),
                cwd = str("cwd"),
            )
        } catch (e: Exception) {
            log.warn("failed to parse ide event: ${e.message}")
            null
        }
    }
}
