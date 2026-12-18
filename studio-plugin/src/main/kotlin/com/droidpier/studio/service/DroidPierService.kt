package com.droidpier.studio.service

import com.droidpier.studio.cli.CliException
import com.droidpier.studio.cli.CliLocator
import com.droidpier.studio.cli.DroidPierCli
import com.droidpier.studio.cli.Snapshot
import com.droidpier.studio.cli.WatchEvent
import com.droidpier.studio.model.Command
import com.droidpier.studio.model.PendingOp
import com.droidpier.studio.settings.DroidPierSettings
import com.intellij.notification.NotificationAction
import com.intellij.notification.NotificationGroupManager
import com.intellij.notification.NotificationType
import com.intellij.openapi.components.Service
import com.intellij.openapi.components.service
import com.intellij.openapi.diagnostic.thisLogger
import com.intellij.openapi.wm.ToolWindowManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.Job
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.timeout
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds

sealed interface DroidPierStatus {
    data object Loading : DroidPierStatus

    data class CliMissing(val tried: List<String>, val fromOverride: Boolean) : DroidPierStatus

    data class Outdated(val cliPath: String, val message: String) : DroidPierStatus

    data class NotLinked(val cliPath: String, val message: String) : DroidPierStatus

    /** The CLI failed; [last] keeps the previous device list visible. */
    data class Failed(val cliPath: String, val message: String, val last: Snapshot?) : DroidPierStatus

    data class Ready(val cliPath: String, val snapshot: Snapshot) : DroidPierStatus
}

val DroidPierStatus.snapshot: Snapshot?
    get() = when (this) {
        is DroidPierStatus.Ready -> snapshot
        is DroidPierStatus.Failed -> last
        else -> null
    }

/**
 * Keeps the DroidPier device list up to date for the whole IDE by following `remote-android devices --json --watch`,
 * falling back to polling, and runs device commands. All CLI work happens on background dispatchers.
 */
@Service(Service.Level.APP)
class DroidPierService(private val cs: CoroutineScope) {
    private val _status = MutableStateFlow<DroidPierStatus>(DroidPierStatus.Loading)
    private val wake = Channel<Unit>(Channel.CONFLATED)
    private val locator = CliLocator()
    private val notified = HashSet<Class<*>>()
    private var loop: Job? = null
    private val _pending = MutableStateFlow<Map<String, PendingOp>>(emptyMap())

    /** Device commands in progress, by device name. */
    val pending: StateFlow<Map<String, PendingOp>> = _pending.asStateFlow()

    val status: StateFlow<DroidPierStatus>
        get() {
            ensureStarted()
            return _status.asStateFlow()
        }

    fun ensureStarted() {
        synchronized(this) {
            if (loop == null) loop = cs.launch(Dispatchers.IO) { runLoop() }
        }
    }

    /** Re-detects the CLI and restarts the watch, e.g. after the settings changed or the user pressed refresh. */
    fun restart() {
        synchronized(this) {
            loop?.cancel()
            loop = cs.launch(Dispatchers.IO) { runLoop() }
        }
    }

    /** Application-lifetime scope for UI-triggered work that must not block the EDT. */
    val coroutineScope: CoroutineScope
        get() = cs

    fun locateCli() = locator.locate(DroidPierSettings.getInstance().cliPath)

    /** Fetches one snapshot now, without disturbing the watch. Returns null when the CLI is unavailable. */
    suspend fun refreshNow(): Snapshot? = withContext(Dispatchers.IO) {
        val path = locateCli().path ?: return@withContext null
        try {
            DroidPierCli(path).snapshot().also { publish(DroidPierStatus.Ready(path.toString(), it)) }
        } catch (e: CliException) {
            thisLogger().info("DroidPier refresh failed: ${e.message}")
            null
        }
    }

    /** Runs `remote-android device <command> NAME [extra…] --json` and refreshes the list. */
    suspend fun run(command: Command, name: String, extra: List<String> = emptyList()): Unit = withContext(Dispatchers.IO) {
        val path = locateCli().path ?: throw CliException.Failed("cli_missing", CLI_MISSING_MESSAGE)
        try {
            DroidPierCli(path).device(command.verb, name, extra)
        } finally {
            refreshNow()
        }
    }

    /** Marks [name] as busy with [op] while [block] runs, so Device Manager and the tool window show progress. */
    suspend fun <T> withPending(name: String, op: PendingOp, block: suspend () -> T): T {
        _pending.update { it + (name to op) }
        try {
            return block()
        } finally {
            _pending.update { if (it[name] == op) it - name else it }
        }
    }

    @OptIn(FlowPreview::class)
    private suspend fun runLoop() {
        var backoff = MIN_BACKOFF
        var polling = false
        while (true) {
            val location = locateCli()
            val path = location.path
            if (path == null) {
                publish(DroidPierStatus.CliMissing(location.tried.map { it.toString() }, location.fromOverride))
                sleep(30.seconds)
                continue
            }
            val cli = DroidPierCli(path)
            val pathText = path.toString()
            try {
                if (polling) {
                    publish(DroidPierStatus.Ready(pathText, cli.snapshot()))
                    backoff = MIN_BACKOFF
                    sleep(POLL_INTERVAL)
                    continue
                }
                // The CLI sends a snapshot at least every 30 s, so a silent watch is restarted.
                cli.watch().timeout(WATCH_SILENCE).collect { event ->
                    when (event) {
                        is WatchEvent.Update -> publish(DroidPierStatus.Ready(pathText, event.snapshot))
                        is WatchEvent.Problem ->
                            publish(DroidPierStatus.Failed(pathText, event.error.message.orEmpty(), _status.value.snapshot))
                    }
                    backoff = MIN_BACKOFF
                }
            } catch (e: CliException.NotLinked) {
                publish(DroidPierStatus.NotLinked(pathText, e.message.orEmpty()))
                sleep(30.seconds)
                continue
            } catch (e: CliException.Outdated) {
                if (!polling) {
                    // Older CLIs may support `devices --json` but not `--watch`.
                    polling = true
                    continue
                }
                publish(DroidPierStatus.Outdated(pathText, e.message.orEmpty()))
                polling = false
                sleep(60.seconds)
                continue
            } catch (e: CliException) {
                publish(DroidPierStatus.Failed(pathText, e.message.orEmpty(), _status.value.snapshot))
            } catch (e: TimeoutCancellationException) {
                currentCoroutineContext().ensureActive()
                thisLogger().info("DroidPier watch was silent for $WATCH_SILENCE; restarting")
            }
            sleep(backoff)
            backoff = (backoff * 2).coerceAtMost(MAX_BACKOFF)
        }
    }

    private suspend fun sleep(duration: Duration) {
        withTimeoutOrNull(duration) { wake.receive() }
    }

    private fun publish(status: DroidPierStatus) {
        _status.value = status
        val message = when (status) {
            is DroidPierStatus.CliMissing -> CLI_MISSING_MESSAGE
            is DroidPierStatus.NotLinked -> "이 노트북이 DroidPier 웹 콘솔에 연결되어 있지 않습니다. 웹 콘솔의 내 계정 → 노트북 연결에서 설치 명령을 실행하세요."
            is DroidPierStatus.Outdated -> status.message
            else -> return
        }
        if (synchronized(notified) { notified.add(status.javaClass) }) notify(message)
    }

    private fun notify(message: String) {
        val notification = NotificationGroupManager.getInstance().getNotificationGroup(NOTIFICATION_GROUP)
            .createNotification("DroidPier", message, NotificationType.WARNING)
        notification.addAction(NotificationAction.create("DroidPier 창 열기") { e, n ->
            e.project?.let { ToolWindowManager.getInstance(it).getToolWindow(TOOL_WINDOW_ID)?.show() }
            n.expire()
        })
        notification.notify(null)
    }

    companion object {
        const val NOTIFICATION_GROUP = "DroidPier"
        const val TOOL_WINDOW_ID = "DroidPier"
        const val CLI_MISSING_MESSAGE =
            "remote-android를 찾을 수 없습니다. 웹 콘솔의 설치 명령으로 설치하거나 설정 → 도구 → DroidPier에서 경로를 지정하세요."

        private val MIN_BACKOFF = 2.seconds
        private val MAX_BACKOFF = 30.seconds
        private val POLL_INTERVAL = 15.seconds
        private val WATCH_SILENCE = 90.seconds

        fun getInstance(): DroidPierService = service()
    }
}
