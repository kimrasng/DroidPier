package com.droidpier.studio.model

import com.droidpier.studio.cli.DeviceKind
import com.droidpier.studio.cli.RemoteDevice
import com.droidpier.studio.cli.RemoteState

/** State of the matching device on the local adb server, when there is one. */
enum class AdbState { ONLINE, OFFLINE, UNAUTHORIZED, OTHER }

/** A command the user started from Studio and that has not finished yet. */
enum class PendingOp { STARTING, STOPPING, CONNECTING, DISCONNECTING }

enum class Severity { INFO, WARNING, ERROR }

/** `remote-android device <verb>` subcommands. */
enum class Command(val verb: String, val label: String) {
    START("start", "시작"),
    STOP("stop", "중지"),
    CONNECT("connect", "연결"),
    DISCONNECT("disconnect", "연결 해제"),
}

data class Problem(val severity: Severity, val message: String)

data class ActionView(val label: String, val enabled: Boolean)

/** Everything Device Manager and the tool window show for one device, independent of Studio classes. */
data class DeviceView(
    val title: String,
    val status: String,
    val transitioning: Boolean,
    val ready: Boolean,
    val problem: Problem?,
    val activation: ActionView,
    val deactivation: ActionView,
)

object DeviceViews {
    fun title(name: String) = "$name · DroidPier"

    fun kindLabel(kind: DeviceKind) = when (kind) {
        DeviceKind.AVD -> "가상 기기"
        DeviceKind.PHONE -> "실기기"
        DeviceKind.UNKNOWN -> "기기"
    }

    /** Commands the play button runs, in order. */
    fun activationCommands(remote: RemoteDevice): List<Command> = when {
        remote.kind == DeviceKind.AVD && remote.state != RemoteState.RUNNING && remote.state != RemoteState.STARTING ->
            listOf(Command.START, Command.CONNECT)
        remote.connected -> emptyList()
        else -> listOf(Command.CONNECT)
    }

    /** Command the stop button runs: AVDs are stopped on the server, phones are only disconnected. */
    fun deactivationCommand(remote: RemoteDevice): Command =
        if (remote.kind == DeviceKind.AVD) Command.STOP else Command.DISCONNECT

    fun compute(remote: RemoteDevice, agentRunning: Boolean, adb: AdbState?, pending: PendingOp?): DeviceView {
        val isAvd = remote.kind == DeviceKind.AVD
        var problem: Problem? = null
        var transitioning = false
        var ready = false
        val status = when {
            pending != null -> {
                transitioning = true
                when (pending) {
                    PendingOp.STARTING -> "시작 중…"
                    PendingOp.STOPPING -> "중지 중…"
                    PendingOp.CONNECTING -> "연결 중…"
                    PendingOp.DISCONNECTING -> "연결 해제 중…"
                }
            }
            adb == AdbState.ONLINE -> {
                ready = true
                if (isAvd) "실행 중 · 연결됨" else "연결됨"
            }
            adb == AdbState.UNAUTHORIZED -> {
                problem = Problem(
                    Severity.WARNING,
                    if (isAvd) "AVD가 이 노트북의 ADB 키를 신뢰하지 않습니다. 관리자에게 웹 콘솔의 키 교체를 요청하세요."
                    else "기기에서 이 노트북의 USB 디버깅을 허용하세요.",
                )
                "인증 필요"
            }
            adb == AdbState.OFFLINE -> "오프라인"
            adb == AdbState.OTHER -> "연결 중…".also { transitioning = true }
            remote.state == RemoteState.STARTING -> "시작 중…".also { transitioning = true }
            remote.state == RemoteState.STOPPING -> "중지 중…".also { transitioning = true }
            remote.state == RemoteState.ERROR -> {
                problem = Problem(Severity.ERROR, remote.message.ifBlank { "서버에서 기기 오류를 보고했습니다." })
                "오류"
            }
            isAvd && remote.state == RemoteState.STOPPED -> "중지됨"
            remote.connected -> "연결됨 · adb 확인 중"
            isAvd && remote.state == RemoteState.UNKNOWN -> "상태 알 수 없음"
            else -> {
                if (!agentRunning) {
                    problem = Problem(
                        Severity.WARNING,
                        "백그라운드 에이전트가 실행 중이 아닙니다. 터미널에서 remote-android agent를 실행하거나 웹 콘솔의 설치 명령을 다시 실행하세요.",
                    )
                }
                if (isAvd) "실행 중 · 연결 안 됨" else "연결 안 됨"
            }
        }
        if (problem == null && remote.message.isNotBlank()) problem = Problem(Severity.INFO, remote.message)

        val idle = pending == null && remote.state != RemoteState.STARTING && remote.state != RemoteState.STOPPING
        val activationLabel = activationCommands(remote).firstOrNull()?.label ?: Command.CONNECT.label
        val activation = ActionView(
            label = activationLabel,
            enabled = idle && adb == null && activationCommands(remote).isNotEmpty(),
        )
        val deactivation = if (isAvd) {
            ActionView(Command.STOP.label, idle && remote.state in setOf(RemoteState.RUNNING, RemoteState.ERROR, RemoteState.UNKNOWN))
        } else {
            ActionView(Command.DISCONNECT.label, idle && (adb != null || remote.connected))
        }
        return DeviceView(title(remote.name), status, transitioning, ready, problem, activation, deactivation)
    }
}
