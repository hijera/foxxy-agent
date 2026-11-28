package dev.foxxycode.intellij.process

import com.intellij.execution.configurations.GeneralCommandLine
import com.intellij.execution.process.KillableProcessHandler
import com.intellij.execution.process.ProcessAdapter
import com.intellij.execution.process.ProcessEvent
import com.intellij.openapi.Disposable
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.diagnostic.logger
import com.intellij.openapi.progress.ProgressIndicator
import com.intellij.openapi.progress.ProgressManager
import com.intellij.openapi.progress.Task
import com.intellij.openapi.project.Project
import com.intellij.openapi.util.Key
import com.intellij.util.concurrency.annotations.RequiresBackgroundThread
import com.intellij.util.io.BaseOutputReader
import com.intellij.util.execution.ParametersListUtil
import com.google.gson.JsonParser
import dev.foxxycode.intellij.FoxxyCodeBundle
import dev.foxxycode.intellij.FoxxyCodeLocaleState
import dev.foxxycode.intellij.FoxxyCodeNotifications
import dev.foxxycode.intellij.binary.FoxxyCodeBinaryResolver
import dev.foxxycode.intellij.settings.FoxxyCodeSettings
import dev.foxxycode.intellij.ui.FoxxyCodeLanguageListener
import java.io.File
import java.net.HttpURLConnection
import java.net.URI
import java.util.concurrent.CancellationException
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit

/**
 * Owns either a per-project `foxxycode http` subprocess or a connection to the
 * shared `foxxycode serve`: launch, readiness polling, restart, shutdown.
 * The foxxycode binary is bundled with the plugin and resolved by [FoxxyCodeBinaryResolver].
 * Registered as a projectService in plugin.xml (kept annotation-free for 212 compatibility).
 */
class FoxxyCodeProcessManager(private val project: Project) : Disposable {
    private val log = logger<FoxxyCodeProcessManager>()
    private val launchGate = BackendLaunchGate()

    @Volatile
    private var handler: KillableProcessHandler? = null

    @Volatile
    private var sharedAttached = false

    /** Backends already told to die, whose exit the next launch waits for. */
    private val terminating = CopyOnWriteArrayList<KillableProcessHandler>()

    @Volatile
    var baseUrl: String? = null
        private set

    val isRunning: Boolean
        get() = if (sharedAttached) baseUrl != null else handler?.let { !it.isProcessTerminated } ?: false

    /** Ensures the server is running and ready, then invokes [onReady]/[onError] on the EDT. */
    fun ensureStarted(onReady: (String) -> Unit, onError: (String) -> Unit) {
        val ticket = launchGate.ticket()
        if (!launchGate.isCurrent(ticket) || project.isDisposed) return
        val url = baseUrl
        if (isRunning && url != null) {
            onReady(url)
            return
        }
        ProgressManager.getInstance().run(object : Task.Backgroundable(project, FoxxyCodeBundle.message("process.task.starting"), false) {
            override fun run(indicator: ProgressIndicator) {
                try {
                    val ready = startAndWait(indicator, ticket)
                    ApplicationManager.getApplication().invokeLater {
                        if (launchGate.isCurrent(ticket) && !project.isDisposed) onReady(ready)
                    }
                } catch (_: CancellationException) {
                    // Closing the panel invalidates both queued and in-flight launches.
                } catch (e: Exception) {
                    if (!launchGate.isCurrent(ticket)) return
                    log.warn("FoxxyCode failed to start", e)
                    ApplicationManager.getApplication().invokeLater {
                        if (launchGate.isCurrent(ticket) && !project.isDisposed) onError(e.message ?: e.toString())
                    }
                }
            }
        })
    }

    fun restart(onReady: (String) -> Unit, onError: (String) -> Unit) {
        if (!FoxxyCodeSettings.getInstance().state.sharedServer) {
            stop()
            ensureStarted(onReady, onError)
            return
        }
        val ticket = launchGate.ticket()
        ProgressManager.getInstance().run(object : Task.Backgroundable(project, FoxxyCodeBundle.message("process.status.restarting"), false) {
            override fun run(indicator: ProgressIndicator) {
                try {
                    val ready = restartSharedAndWait(indicator, ticket)
                    ApplicationManager.getApplication().invokeLater {
                        if (launchGate.isCurrent(ticket) && !project.isDisposed) onReady(ready)
                    }
                } catch (_: CancellationException) {
                    // A newer launch or a closed panel superseded this restart.
                } catch (e: Exception) {
                    if (!launchGate.isCurrent(ticket)) return
                    log.warn("FoxxyCode failed to restart", e)
                    ApplicationManager.getApplication().invokeLater {
                        if (launchGate.isCurrent(ticket) && !project.isDisposed) onError(e.message ?: e.toString())
                    }
                }
            }
        })
    }

    @Synchronized
    private fun startAndWait(indicator: ProgressIndicator, ticket: Any): String {
        launchGate.run(ticket) { indicator.checkCanceled() }
        baseUrl?.let { if (isRunning) return it }
        val started = System.nanoTime()
        fun stage(name: String) = log.info("[foxxycode] startup stage=$name elapsed_ms=${(System.nanoTime() - started) / 1_000_000}")
        stage("start")
        launchGate.run(ticket) { signalStop() }
        // A backend still holding the port would make the fresh one die on bind, and on Windows
        // one still holding its image file would block the next plugin update. This is the
        // background task, so waiting here is free.
        awaitTerminated(RESTART_WAIT_MS)

        val settings = FoxxyCodeSettings.getInstance().state
        // The first launch after a plugin update copies the binary out of the plugin directory,
        // which takes a moment; say so rather than looking stuck.
        indicator.text = FoxxyCodeBundle.message("process.indicator.staging")
        val binary = FoxxyCodeBinaryResolver.resolveForLaunch()
            ?: throw IllegalStateException(FoxxyCodeBundle.message("process.error.binaryNotFound"))
        if (settings.sharedServer) return startSharedAndWait(indicator, ticket, settings, binary)

        val host = settings.host.ifBlank { "127.0.0.1" }
        val port = PortUtil.pick(settings.fixedPort)
        // A fixed port can simply be taken - by another IDE window (the port setting is
        // application-wide while this service is per project) or by the previous backend that
        // a plugin update is still shutting down. Waiting covers the second case; the first
        // one has to be told to the user, because the process would otherwise die on bind and
        // surface as the generic "exited before becoming ready".
        if (settings.fixedPort in 1..65535 && !PortUtil.awaitAvailable(port, host)) {
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.portInUse", port.toString()))
        }

        val cmd = GeneralCommandLine(binary.absolutePath)
            .withParameters("http", "-H", host, "-P", port.toString())
        project.basePath?.let { cmd.addParameters("--cwd", it) }
        if (settings.foxxycodeHome.isNotBlank()) cmd.addParameters("--home", settings.foxxycodeHome)
        // Panels default to guarded planning: the model may not leave plan mode itself.
        cmd.addParameters("--plan-no-self-run=" + settings.planNoSelfRun)
        if (settings.extraArgs.isNotBlank()) cmd.addParameters(ParametersListUtil.parse(settings.extraArgs))
        stage("proxy_resolution_start")
        val proxy = ProxyEnvironment.resolveProxyEnvironment()
        stage("proxy_resolution_end")
        log.info("[foxxycode] " + ProxyEnvironment.describe(proxy))
        cmd.withEnvironment(proxy.env)
        cmd.withWorkDirectory(project.basePath ?: System.getProperty("user.home"))

        indicator.text = FoxxyCodeBundle.message("process.indicator.launching", host, port.toString())
        stage("process_launch_start")
        recentOutput.clear()
        // The backend is a long-running server that prints almost nothing after startup. The
        // default reader polls it as if output were imminent, which the IDE itself warns about
        // ("Process hasn't generated any output for a long time") and which costs CPU for
        // nothing.
        launchGate.run(ticket) {
            val h = object : KillableProcessHandler(cmd) {
                override fun readerOptions(): BaseOutputReader.Options =
                    BaseOutputReader.Options.forMostlySilentProcess()
            }
            // `foxxycode http` blocks in ListenAndServe with no signal handling, so a soft kill would
            // be reported as delivered and the hard one skipped - leaving the backend alive. With it
            // off, destroyProcess() goes straight to the recursive kill, which also takes down the
            // shells and MCP servers the backend spawned.
            h.setShouldKillProcessSoftly(false)
            stage("process_launch_end")
            h.addProcessListener(object : ProcessAdapter() {
                override fun onTextAvailable(event: ProcessEvent, outputType: Key<*>) {
                    val line = event.text.trimEnd()
                    log.info("[foxxycode] " + line)
                    rememberOutput(line)
                }

                override fun processTerminated(event: ProcessEvent) {
                    log.info("[foxxycode] process terminated, exit=${event.exitCode}")
                    // Read both before they are cleared: `terminating` is this project's record
                    // that the stop was asked for, and a null baseUrl means the backend never
                    // finished starting (waitForReady reports that case itself).
                    val report = shouldReportBackendExit(
                        deliberate = terminating.contains(h),
                        reapingAll = FoxxyCodeBackends.isReapingAll,
                        hadBecomeReady = handler === h && baseUrl != null,
                    )
                    synchronized(launchGate) {
                        if (handler === h) {
                            handler = null
                            baseUrl = null
                        }
                    }
                    terminating.remove(h)
                    FoxxyCodeBackends.unregister(h)
                    if (report) reportUnexpectedExit(event.exitCode)
                }
            })
            h.startNotify()
            handler = h
            FoxxyCodeBackends.register(h)
        }

        val url = "http://$host:$port/"
        stage("readiness_start")
        waitForReady(url, indicator)
        stage("readiness_end")
        launchGate.run(ticket) { baseUrl = url }
        stage("locale_start")
        adoptBackendLocale(url)
        stage("ready")
        log.info("FoxxyCode ready at $url")
        return url
    }

    private enum class SharedProbe { READY, OUTDATED, UNAVAILABLE }

    private fun startSharedAndWait(
        indicator: ProgressIndicator,
        ticket: Any,
        settings: FoxxyCodeSettings.State,
        binary: File,
    ): String {
        launchGate.run(ticket) { sharedAttached = true }
        try {
            val host = settings.host.ifBlank { "127.0.0.1" }
            val port = if (settings.fixedPort in 1..65535) settings.fixedPort else DEFAULT_SHARED_PORT
            val url = "http://$host:$port/"
            indicator.text = FoxxyCodeBundle.message("process.indicator.launching", host, port.toString())
            when (probeSharedServer(url)) {
                SharedProbe.READY -> {
                    launchGate.run(ticket) { baseUrl = url }
                    adoptBackendLocale(url)
                    log.info("FoxxyCode attached to shared server at $url")
                    return url
                }
                SharedProbe.OUTDATED -> throw IllegalStateException(FoxxyCodeBundle.message("process.error.sharedOutdated"))
                SharedProbe.UNAVAILABLE -> {}
            }

            val args = mutableListOf("serve", "--daemon", "-H", host, "-P", port.toString())
            project.basePath?.let { args.addAll(listOf("--cwd", it)) }
            if (settings.foxxycodeHome.isNotBlank()) args.addAll(listOf("--home", settings.foxxycodeHome))
            args.add("--plan-no-self-run=" + settings.planNoSelfRun)
            if (settings.extraArgs.isNotBlank()) args.addAll(ParametersListUtil.parse(settings.extraArgs))
            val output = runServeCommand(binary, args, 30_000L)
            waitForSharedReady(url, indicator, ticket, output)
            launchGate.run(ticket) { baseUrl = url }
            adoptBackendLocale(url)
            log.info("FoxxyCode shared server ready at $url")
            return url
        } catch (e: Exception) {
            launchGate.run(ticket) {
                sharedAttached = false
                baseUrl = null
            }
            throw e
        }
    }

    private fun restartSharedAndWait(indicator: ProgressIndicator, ticket: Any): String {
        indicator.text = FoxxyCodeBundle.message("process.indicator.staging")
        val binary = FoxxyCodeBinaryResolver.resolveForLaunch()
            ?: throw IllegalStateException(FoxxyCodeBundle.message("process.error.binaryNotFound"))
        val settings = FoxxyCodeSettings.getInstance().state
        val args = mutableListOf("serve", "stop")
        if (settings.foxxycodeHome.isNotBlank()) args.addAll(listOf("--home", settings.foxxycodeHome))
        runServeCommand(binary, args, 50_000L)
        launchGate.run(ticket) { signalStop() }
        return startSharedAndWait(indicator, ticket, settings, binary)
    }

    private fun runServeCommand(binary: File, args: List<String>, timeoutMs: Long): String {
        val cmd = GeneralCommandLine(binary.absolutePath).withParameters(args)
        val proxy = ProxyEnvironment.resolveProxyEnvironment()
        log.info("[foxxycode] " + ProxyEnvironment.describe(proxy))
        cmd.withEnvironment(proxy.env)
        cmd.withWorkDirectory(project.basePath ?: System.getProperty("user.home"))
        val process = cmd.createProcess()
        if (!process.waitFor(timeoutMs, TimeUnit.MILLISECONDS)) {
            process.destroyForcibly()
            throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", "command timeout"))
        }
        val output = process.inputStream.bufferedReader().use { it.readText() }.trim()
        if (output.isNotEmpty()) log.info("[foxxycode] $output")
        return output
    }

    private fun probeSharedServer(baseUrl: String): SharedProbe {
        return try {
            val conn = URI.create(baseUrl + "foxxycode/project").toURL().openConnection() as HttpURLConnection
            conn.connectTimeout = 1500
            conn.readTimeout = 1500
            conn.requestMethod = "GET"
            val code = conn.responseCode
            val body = if (code == 200) conn.inputStream.bufferedReader().use { it.readText() } else ""
            conn.disconnect()
            if (code != 200) return SharedProbe.UNAVAILABLE
            val json = JsonParser.parseString(body).asJsonObject
            if (json.get("object")?.asString != "foxxycode.project") return SharedProbe.UNAVAILABLE
            val header = json.get("workspace_header")?.asString
            if (header == WORKSPACE_HEADER) SharedProbe.READY else SharedProbe.OUTDATED
        } catch (_: Exception) {
            SharedProbe.UNAVAILABLE
        }
    }

    private fun waitForSharedReady(url: String, indicator: ProgressIndicator, ticket: Any, launchOutput: String) {
        val deadline = System.currentTimeMillis() + 30_000
        while (System.currentTimeMillis() < deadline) {
            launchGate.run(ticket) { indicator.checkCanceled() }
            when (probeSharedServer(url)) {
                SharedProbe.READY -> return
                SharedProbe.OUTDATED -> throw IllegalStateException(FoxxyCodeBundle.message("process.error.sharedOutdated"))
                SharedProbe.UNAVAILABLE -> Thread.sleep(300)
            }
        }
        val detail = if (launchOutput.isBlank()) "timeout" else launchOutput
        throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", detail))
    }

    /**
     * Fetch `ui.locale` from the backend config (the single app-wide language
     * source) and adopt it before the browser panel loads, so its `?lang=` and
     * the plugin chrome agree from the first frame. Best-effort: any failure
     * keeps the current locale. Publishes a language-change notification when
     * the value actually changed so already-open panels re-localize.
     */
    private fun adoptBackendLocale(url: String) {
        val locale = try {
            val conn = URI.create(url + "foxxycode/config").toURL().openConnection() as HttpURLConnection
            conn.connectTimeout = 3000
            conn.readTimeout = 3000
            conn.requestMethod = "GET"
            val code = conn.responseCode
            val body = if (code in 200..299) conn.inputStream.bufferedReader().use { it.readText() } else null
            conn.disconnect()
            body?.let {
                val o = JsonParser.parseString(it).asJsonObject
                val ui = if (o.has("ui") && o.get("ui").isJsonObject) o.getAsJsonObject("ui") else null
                val raw = ui?.let { u -> if (u.has("locale") && !u.get("locale").isJsonNull) u.get("locale").asString else null }
                if (raw == "en" || raw == "ru") raw else null
            }
        } catch (e: Exception) {
            log.info("could not read backend ui.locale: ${e.message}")
            return
        }
        if (FoxxyCodeLocaleState.update(locale)) {
            ApplicationManager.getApplication().invokeLater {
                ApplicationManager.getApplication().messageBus
                    .syncPublisher(FoxxyCodeLanguageListener.TOPIC)
                    .languageChanged()
            }
        }
    }

    /**
     * Tell the user the backend died. A balloon, not the panel's own error view: the panel
     * would swap the whole chat for an error message and throw away the transcript that is
     * still on screen and still worth reading.
     */
    private fun reportUnexpectedExit(exitCode: Int) {
        val detail = recentOutputText().trim()
        val body = FoxxyCodeBundle.message("process.error.backendExited", exitCode) +
            if (detail.isEmpty()) "" else "<br/><br/>" + htmlEscape(detail)
        ApplicationManager.getApplication().invokeLater {
            FoxxyCodeNotifications.error(
                project,
                FoxxyCodeBundle.message("notification.title.backendExited"),
                body,
            )
        }
    }

    /** The backend prints plain text; a notification body is rendered as HTML. */
    private fun htmlEscape(text: String): String =
        text
            .replace("&", "&amp;")
            .replace("<", "&lt;")
            .replace(">", "&gt;")
            .replace("\n", "<br/>")

    /** Last lines the backend printed, kept so a startup failure can quote them to the user. */
    private val recentOutput = ArrayDeque<String>()

    private fun rememberOutput(line: String) {
        if (line.isBlank()) return
        synchronized(recentOutput) {
            recentOutput.addLast(line)
            while (recentOutput.size > MAX_REMEMBERED_OUTPUT) recentOutput.removeFirst()
        }
    }

    /** The remembered backend output as one block, or "" when it printed nothing. */
    private fun recentOutputText(): String = synchronized(recentOutput) { recentOutput.joinToString("\n") }

    private fun waitForReady(url: String, indicator: ProgressIndicator) {
        val probe = url + "v1/models"
        val deadline = System.currentTimeMillis() + 30_000
        var lastError = "timeout"
        while (System.currentTimeMillis() < deadline) {
            if (!isRunning) {
                // The backend already said why it died - "bind: address already in use", a bad
                // config key, a missing provider. Quoting it beats the generic guess.
                val detail = recentOutputText()
                val base = FoxxyCodeBundle.message("process.error.exitedBeforeReady")
                throw IllegalStateException(if (detail.isEmpty()) base else "$base\n\n$detail")
            }
            indicator.checkCanceled()
            try {
                val conn = URI.create(probe).toURL().openConnection() as HttpURLConnection
                conn.connectTimeout = 1500
                conn.readTimeout = 1500
                conn.requestMethod = "GET"
                val code = conn.responseCode
                conn.disconnect()
                if (code in 200..499) return // server is accepting requests
            } catch (e: Exception) {
                lastError = e.message ?: e.toString()
            }
            Thread.sleep(300)
        }
        throw IllegalStateException(FoxxyCodeBundle.message("process.error.notReady", lastError))
    }

    /**
     * Tells the backend to terminate and forgets it. Never blocks: this runs on the EDT during
     * dispose()/plugin unload/restart, where waiting would freeze the whole IDE. The wait lives
     * in [awaitTerminated], which every caller schedules off the EDT.
     *
     * Not `@Synchronized` on purpose: `startAndWait` holds that lock for as long as the readiness
     * probe runs, and dispose()/restart call this from the EDT.
     */
    private fun signalStop() {
        if (sharedAttached) {
            sharedAttached = false
            handler = null
            baseUrl = null
            return
        }
        val h = handler
        handler = null
        baseUrl = null
        if (h != null && !h.isProcessTerminated) {
            terminating.addIfAbsent(h)
            try {
                h.destroyProcess()
            } catch (e: Exception) {
                log.warn("Error stopping FoxxyCode", e)
            }
        }
    }

    /**
     * Stops the backend without disposing the project service, so the panel can reopen it.
     *
     * Called from the EDT when the tool window hides. [BackendLaunchGate.cancel] takes the gate
     * monitor, which a concurrent launch holds while it creates the process, so in that window
     * this blocks the EDT until the creation finishes - bounded by the short, non-blocking
     * actions the gate contract allows, and deliberate: the stop must either see and kill the
     * fresh handler, or be invalidated before it spawns. The wait for actual termination runs
     * on a pooled thread ([awaitTerminated]), never on the EDT.
     */
    fun stop() {
        launchGate.cancel { signalStop() }
        ApplicationManager.getApplication().executeOnPooledThread { awaitTerminated(DISPOSE_WAIT_MS) }
    }

    /**
     * Waits for everything [signalStop] signalled to actually exit, killing whatever is left
     * along with its children. Blocking; never call from the EDT.
     */
    @RequiresBackgroundThread
    private fun awaitTerminated(budgetMs: Long) {
        val pending = terminating.toList()
        if (pending.isEmpty()) return
        val survivors = ProcessReaper.reapAll(pending.map { FoxxyCodeBackends.asKillable(it) }, budgetMs)
        if (survivors > 0) log.warn("$survivors FoxxyCode backend(s) still alive after ${budgetMs}ms")
        terminating.removeAll(pending)
        for (h in pending) FoxxyCodeBackends.unregister(h)
    }

    override fun dispose() {
        launchGate.cancel(close = true) { signalStop() }
        // Project close and plugin unload both land here on the EDT, so the wait moves to a
        // pooled thread - but it has to happen: an unwaited backend outlives the IDE on Windows.
        ApplicationManager.getApplication().executeOnPooledThread { awaitTerminated(DISPOSE_WAIT_MS) }
    }

    companion object {
        private const val DEFAULT_SHARED_PORT = 12345
        private const val WORKSPACE_HEADER = "X-FoxxyCode-Workspace"

        /** Enough backend output to carry a stack-free error message, not enough to flood a balloon. */
        private const val MAX_REMEMBERED_OUTPUT = 20

        /** How long a relaunch waits for the outgoing backend to release its port. */
        private const val RESTART_WAIT_MS = 2_500L

        /** How long project close waits for the backend, on a pooled thread. */
        private const val DISPOSE_WAIT_MS = 3_000L

        fun getInstance(project: Project): FoxxyCodeProcessManager =
            project.getService(FoxxyCodeProcessManager::class.java)
    }
}
