package com.droidpier.studio.ui

import com.droidpier.studio.cli.CliException
import com.droidpier.studio.cli.CliLocator
import com.droidpier.studio.cli.DeviceKind
import com.droidpier.studio.cli.RemoteDevice
import com.droidpier.studio.model.Command
import com.droidpier.studio.model.DeviceViews
import com.droidpier.studio.model.PendingOp
import com.droidpier.studio.service.DroidPierService
import com.android.tools.idea.sdk.IdeSdks
import com.intellij.ide.BrowserUtil
import com.intellij.notification.NotificationAction
import com.intellij.notification.NotificationGroupManager
import com.intellij.notification.NotificationType
import com.intellij.openapi.application.EDT
import com.intellij.openapi.diagnostic.thisLogger
import com.intellij.openapi.project.Project
import com.intellij.openapi.ui.Messages
import com.intellij.openapi.wm.ToolWindowManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.nio.file.Path

/**
 * "화면 보기": Running Devices cannot show bridged `emulator-55xx` AVDs (Studio streams emulators over local gRPC),
 * so the screen is shown with scrcpy when it is installed, or the AVD is reconnected as a network device
 * (`--as device`), which Studio mirrors like a physical phone.
 */
object ScreenViewer {
    const val SCRCPY_URL = "https://github.com/Genymobile/scrcpy"
    private const val RUNNING_DEVICES = "Running Devices"

    fun show(project: Project?, device: RemoteDevice, cs: CoroutineScope) {
        cs.launch(Dispatchers.EDT) {
            val scrcpy = withContext(Dispatchers.IO) { CliLocator().findTool("scrcpy") }
            when {
                device.serial.isBlank() || !device.connected -> notify(project, "${device.name}이(가) 연결되어 있지 않습니다. 먼저 연결하세요.", NotificationType.WARNING)
                scrcpy != null -> withContext(Dispatchers.IO) { launchScrcpy(project, scrcpy, device) }
                isBridgedEmulator(device) -> offerDeviceMode(project, device, cs)
                else -> openRunningDevices(project)
            }
        }
    }

    fun isBridgedEmulator(device: RemoteDevice) = device.kind == DeviceKind.AVD && device.serial.startsWith("emulator-")

    private fun launchScrcpy(project: Project?, scrcpy: Path, device: RemoteDevice) {
        try {
            val builder = ProcessBuilder(scrcpy.toString(), "-s", device.serial, "--window-title", DeviceViews.title(device.name))
                .redirectErrorStream(true)
                .redirectOutput(ProcessBuilder.Redirect.DISCARD)
            // Studio started from the Dock has no adb on PATH; point scrcpy at the IDE's SDK.
            adbPath()?.let { builder.environment()["ADB"] = it.path }
            val process = builder.start()
            process.onExit().thenAccept { p ->
                if (p.exitValue() != 0) {
                    notify(project, "scrcpy가 종료 코드 ${p.exitValue()}로 끝났습니다. 터미널에서 scrcpy -s ${device.serial}를 실행해 원인을 확인하세요.", NotificationType.WARNING)
                }
            }
        } catch (e: Exception) {
            thisLogger().warn("Could not start scrcpy", e)
            notify(project, "scrcpy를 실행하지 못했습니다: ${e.message}", NotificationType.ERROR)
        }
    }

    private suspend fun offerDeviceMode(project: Project?, device: RemoteDevice, cs: CoroutineScope) {
        val choice = Messages.showDialog(
            project,
            """
            ${device.name}은(는) 에뮬레이터(${device.serial})로 연결되어 있어 Running Devices에 화면이 나오지 않습니다.

            • scrcpy를 설치하면 에뮬레이터 연결을 유지한 채 별도 창으로 화면을 봅니다(권장).
            • 실기기 방식으로 다시 연결하면 127.0.0.1:<포트> 기기가 되어 Studio의 기기 미러링으로 화면을 볼 수 있습니다. 대신 Studio가 에뮬레이터로 인식하지 않아 에뮬레이터 확장 제어와 콘솔 명령(adb emu)을 쓸 수 없고, 시리얼이 바뀌어 실행 중인 디버그 세션이 끊깁니다. 웹 콘솔이나 DroidPier 창에서 다시 연결하면 에뮬레이터 방식으로 돌아갑니다.
            """.trimIndent(),
            "DroidPier 화면 보기",
            arrayOf("실기기 방식으로 다시 연결", "scrcpy 설치 안내", "취소"),
            0,
            Messages.getQuestionIcon(),
        )
        when (choice) {
            0 -> cs.launch {
                try {
                    DroidPierService.getInstance().withPending(device.name, PendingOp.CONNECTING) {
                        DroidPierService.getInstance().run(Command.CONNECT, device.name, listOf("--as", "device"))
                    }
                    withContext(Dispatchers.EDT) { openRunningDevices(project) }
                } catch (e: CliException) {
                    notify(project, "${device.name} 실기기 방식 연결 실패: ${e.message}", NotificationType.ERROR)
                }
            }
            1 -> BrowserUtil.browse(SCRCPY_URL)
        }
    }

    private fun openRunningDevices(project: Project?) {
        val window = project?.let { ToolWindowManager.getInstance(it).getToolWindow(RUNNING_DEVICES) }
        if (window != null) {
            window.show()
            notify(project, "Running Devices 창의 + 버튼에서 DroidPier 기기를 선택하면 화면이 미러링됩니다.", NotificationType.INFORMATION)
        } else {
            notify(project, "Running Devices 창을 열 수 없습니다. View → Tool Windows → Running Devices에서 기기를 선택하세요.", NotificationType.INFORMATION)
        }
    }

    private fun adbPath(): File? {
        val exe = if (System.getProperty("os.name").startsWith("Windows", ignoreCase = true)) "adb.exe" else "adb"
        val sdk = runCatching { IdeSdks.getInstance().androidSdkPath }.getOrNull()
            ?: System.getenv("ANDROID_HOME")?.let(::File)
        return sdk?.resolve("platform-tools")?.resolve(exe)?.takeIf { it.canExecute() }
    }

    private fun notify(project: Project?, message: String, type: NotificationType) {
        val notification = NotificationGroupManager.getInstance().getNotificationGroup(DroidPierService.NOTIFICATION_GROUP)
            .createNotification("DroidPier", message, type)
        if (message.contains("scrcpy")) {
            notification.addAction(NotificationAction.createSimple("scrcpy 안내") { BrowserUtil.browse(SCRCPY_URL) })
        }
        notification.notify(project)
    }
}
