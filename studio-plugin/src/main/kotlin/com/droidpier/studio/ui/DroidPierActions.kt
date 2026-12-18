package com.droidpier.studio.ui

import com.android.tools.idea.deviceprovisioner.DEVICE_HANDLE_KEY
import com.droidpier.studio.cli.RemoteDevice
import com.droidpier.studio.model.DeviceViews
import com.droidpier.studio.provisioner.DroidPierDeviceHandle
import com.droidpier.studio.service.DroidPierService
import com.droidpier.studio.service.snapshot
import com.droidpier.studio.settings.DroidPierConfigurable
import com.intellij.ide.BrowserUtil
import com.intellij.openapi.actionSystem.ActionUpdateThread
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.options.ShowSettingsUtil
import com.intellij.openapi.project.DumbAwareAction
import com.intellij.openapi.ui.popup.JBPopupFactory
import com.intellij.openapi.ui.popup.PopupStep
import com.intellij.openapi.ui.popup.util.BaseListPopupStep
import com.intellij.openapi.wm.ToolWindowManager

/** The web console address of the linked laptop, if known. */
internal fun webConsoleUrl(): String? =
    DroidPierService.getInstance().status.value.snapshot?.server?.takeIf { it.startsWith("http://") || it.startsWith("https://") }

class RefreshAction : DumbAwareAction() {
    override fun actionPerformed(e: AnActionEvent) = DroidPierService.getInstance().restart()

    override fun getActionUpdateThread() = ActionUpdateThread.BGT
}

class OpenWebConsoleAction : DumbAwareAction() {
    override fun update(e: AnActionEvent) {
        e.presentation.isEnabled = webConsoleUrl() != null
    }

    override fun actionPerformed(e: AnActionEvent) {
        webConsoleUrl()?.let(BrowserUtil::browse)
    }

    override fun getActionUpdateThread() = ActionUpdateThread.BGT
}

class ShowToolWindowAction : DumbAwareAction() {
    override fun update(e: AnActionEvent) {
        e.presentation.isEnabled = e.project != null
    }

    override fun actionPerformed(e: AnActionEvent) {
        val project = e.project ?: return
        ToolWindowManager.getInstance(project).getToolWindow(DroidPierService.TOOL_WINDOW_ID)?.show()
    }

    override fun getActionUpdateThread() = ActionUpdateThread.BGT
}

/** Shows the screen of a connected DroidPier device: the selected Device Manager row, the only one, or a choice. */
class ShowScreenAction : DumbAwareAction() {
    override fun update(e: AnActionEvent) {
        e.presentation.isEnabled = connectedDevices().isNotEmpty()
    }

    override fun actionPerformed(e: AnActionEvent) {
        val connected = connectedDevices()
        val selected = (e.getData(DEVICE_HANDLE_KEY) as? DroidPierDeviceHandle)?.remote?.takeIf { it.connected }
        val scope = DroidPierService.getInstance().coroutineScope
        val target = selected ?: connected.singleOrNull()
        if (target != null) {
            ScreenViewer.show(e.project, target, scope)
            return
        }
        JBPopupFactory.getInstance().createListPopup(
            object : BaseListPopupStep<RemoteDevice>("화면을 볼 DroidPier 기기", connected) {
                override fun getTextFor(value: RemoteDevice) = DeviceViews.title(value.name)

                override fun onChosen(selectedValue: RemoteDevice, finalChoice: Boolean): PopupStep<*>? {
                    ScreenViewer.show(e.project, selectedValue, scope)
                    return FINAL_CHOICE
                }
            },
        ).showInBestPositionFor(e.dataContext)
    }

    override fun getActionUpdateThread() = ActionUpdateThread.BGT

    private fun connectedDevices(): List<RemoteDevice> =
        DroidPierService.getInstance().status.value.snapshot?.devices.orEmpty().filter { it.connected && it.serial.isNotBlank() }
}

class OpenSettingsAction : DumbAwareAction() {
    override fun actionPerformed(e: AnActionEvent) {
        ShowSettingsUtil.getInstance().showSettingsDialog(e.project, DroidPierConfigurable::class.java)
    }

    override fun getActionUpdateThread() = ActionUpdateThread.BGT
}
