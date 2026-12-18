package com.droidpier.studio.ui

import com.droidpier.studio.cli.CliException
import com.droidpier.studio.cli.DeviceKind
import com.droidpier.studio.cli.RemoteDevice
import com.droidpier.studio.cli.RemoteState
import com.droidpier.studio.cli.Snapshot
import com.droidpier.studio.model.AdbState
import com.droidpier.studio.model.Command
import com.droidpier.studio.model.DeviceViews
import com.droidpier.studio.model.PendingOp
import com.droidpier.studio.service.DroidPierService
import com.droidpier.studio.service.DroidPierStatus
import com.droidpier.studio.service.snapshot
import com.intellij.icons.AllIcons
import com.intellij.notification.NotificationGroupManager
import com.intellij.notification.NotificationType
import com.intellij.openapi.Disposable
import com.intellij.openapi.actionSystem.ActionManager
import com.intellij.openapi.actionSystem.ActionUpdateThread
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.actionSystem.DefaultActionGroup
import com.intellij.openapi.actionSystem.Separator
import com.intellij.openapi.application.EDT
import com.intellij.openapi.project.DumbAware
import com.intellij.openapi.project.DumbAwareAction
import com.intellij.openapi.project.Project
import com.intellij.openapi.ui.SimpleToolWindowPanel
import com.intellij.openapi.util.Disposer
import com.intellij.openapi.wm.ToolWindow
import com.intellij.openapi.wm.ToolWindowFactory
import com.intellij.ui.components.JBLabel
import com.intellij.ui.components.JBScrollPane
import com.intellij.ui.content.ContentFactory
import com.intellij.ui.table.JBTable
import com.intellij.util.ui.JBUI
import com.intellij.util.ui.UIUtil
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.launch
import java.awt.BorderLayout
import java.awt.CardLayout
import javax.swing.JEditorPane
import javax.swing.JPanel
import javax.swing.ListSelectionModel
import javax.swing.event.HyperlinkEvent
import javax.swing.table.AbstractTableModel

class DroidPierToolWindowFactory : ToolWindowFactory, DumbAware {
    override fun createToolWindowContent(project: Project, toolWindow: ToolWindow) {
        val panel = DroidPierPanel(project)
        val content = ContentFactory.getInstance().createContent(panel, "", false)
        Disposer.register(content, panel)
        toolWindow.contentManager.addContent(content)
    }
}

/** Link status, the assigned devices with their commands, and setup help when the laptop is not linked. */
private class DroidPierPanel(private val project: Project) : SimpleToolWindowPanel(true, true), Disposable {
    private val service = DroidPierService.getInstance()
    private val cs = CoroutineScope(SupervisorJob() + Dispatchers.EDT)
    private val header = JBLabel().apply {
        border = JBUI.Borders.empty(8, 10)
    }
    private val model = DeviceTableModel()
    private val table = JBTable(model).apply {
        setSelectionMode(ListSelectionModel.SINGLE_SELECTION)
        setShowGrid(false)
        emptyText.text = "할당된 기기가 없습니다. 관리자에게 웹 콘솔에서 기기 할당을 요청하세요."
    }
    private val help = JEditorPane().apply {
        contentType = "text/html"
        isEditable = false
        isOpaque = false
        border = JBUI.Borders.empty(4, 10)
        putClientProperty(JEditorPane.HONOR_DISPLAY_PROPERTIES, true)
        font = UIUtil.getLabelFont()
        addHyperlinkListener { if (it.eventType == HyperlinkEvent.EventType.ACTIVATED) onLink(it.description) }
    }
    private val cards = CardLayout()
    private val body = JPanel(cards)
    private var status: DroidPierStatus = DroidPierStatus.Loading

    init {
        body.add(JBScrollPane(table), CARD_DEVICES)
        body.add(JBScrollPane(help).apply { border = JBUI.Borders.empty() }, CARD_HELP)
        val center = JPanel(BorderLayout()).apply {
            add(header, BorderLayout.NORTH)
            add(body, BorderLayout.CENTER)
        }
        setContent(center)
        toolbar = createToolbar().component

        cs.launch {
            service.status.combine(service.pending) { s, p -> s to p }.collect { (s, p) -> render(s, p) }
        }
    }

    private fun createToolbar() = ActionManager.getInstance().createActionToolbar(
        "DroidPierToolWindow",
        DefaultActionGroup().apply {
            add(ActionManager.getInstance().getAction("DroidPier.Refresh"))
            add(Separator.create())
            add(DeviceCommandAction(Command.START, AllIcons.Actions.Execute))
            add(DeviceCommandAction(Command.STOP, AllIcons.Actions.Suspend))
            add(DeviceCommandAction(Command.CONNECT, AllIcons.Actions.Lightning))
            add(DeviceCommandAction(Command.DISCONNECT, AllIcons.Actions.Cancel))
            add(ScreenAction())
            add(Separator.create())
            add(ActionManager.getInstance().getAction("DroidPier.OpenWebConsole"))
            add(ActionManager.getInstance().getAction("DroidPier.Settings"))
        },
        true,
    ).apply { targetComponent = this@DroidPierPanel }

    private fun render(status: DroidPierStatus, pending: Map<String, PendingOp>) {
        this.status = status
        val snapshot = status.snapshot
        header.text = headerHtml(status, snapshot)
        header.revalidate()
        header.repaint()
        if (snapshot != null) {
            val selected = selectedDevice()?.name
            model.update(snapshot, pending)
            selected?.let { name -> model.indexOf(name).takeIf { it >= 0 }?.let { table.selectionModel.setSelectionInterval(it, it) } }
            cards.show(body, CARD_DEVICES)
        } else {
            help.text = helpHtml(status)
            help.caretPosition = 0
            cards.show(body, CARD_HELP)
        }
    }

    private fun headerHtml(status: DroidPierStatus, snapshot: Snapshot?): String {
        val lines = mutableListOf<String>()
        when (status) {
            DroidPierStatus.Loading -> lines += "<b>DroidPier</b> · 상태 확인 중…"
            is DroidPierStatus.Ready, is DroidPierStatus.Failed -> {
                val s = snapshot
                if (s != null) {
                    lines += "<b>${esc(s.user.ifBlank { "알 수 없는 사용자" })}</b> · ${esc(s.server)}"
                    lines += if (s.agentRunning) "백그라운드 에이전트 실행 중" else "<font color='#C27D00'>백그라운드 에이전트가 실행 중이 아닙니다</font>"
                }
                if (status is DroidPierStatus.Failed) lines += "<font color='#C75450'>${esc(status.message)}</font>"
            }
            is DroidPierStatus.NotLinked -> lines += "<b>DroidPier</b> · 노트북이 연결되어 있지 않습니다"
            is DroidPierStatus.CliMissing -> lines += "<b>DroidPier</b> · remote-android를 찾을 수 없습니다"
            is DroidPierStatus.Outdated -> lines += "<b>DroidPier</b> · remote-android 업데이트가 필요합니다"
        }
        return "<html>${lines.joinToString("<br>")}</html>"
    }

    private fun helpHtml(status: DroidPierStatus): String {
        val intro = when (status) {
            is DroidPierStatus.CliMissing -> {
                val tried = status.tried.joinToString("") { "<li><code>${esc(it)}</code></li>" }
                "<p>remote-android 실행 파일이 없습니다. 확인한 위치:</p><ul>$tried</ul>" +
                    "<p>다른 위치에 설치했다면 <a href='settings'>설정 → 도구 → DroidPier</a>에서 경로를 지정하세요.</p>"
            }
            is DroidPierStatus.Outdated -> "<p>${esc(status.message)}</p><p>아래 설치 명령을 다시 실행하면 최신 버전으로 업데이트됩니다.</p>"
            is DroidPierStatus.NotLinked -> "<p>이 노트북은 DroidPier 웹 콘솔에 연결되어 있지 않습니다.</p>"
            else -> "<p>상태를 확인하는 중입니다…</p>"
        }
        return """
            <html><body>
            $intro
            <h3>노트북 연결</h3>
            <ol>
              <li>관리자에게 받은 초대 링크로 가입하거나 DroidPier 웹 콘솔에 로그인합니다.</li>
              <li><b>내 계정 → 노트북 연결 → 설치 명령 만들기</b>를 누릅니다. 명령은 10분 동안 한 번만 쓸 수 있습니다.</li>
              <li>macOS·Linux는 터미널, Windows는 PowerShell에서 명령을 실행합니다.<br>
                <code>curl -fsSL http://&lt;콘솔&gt;/install.sh | sh -s -- &lt;토큰&gt;</code><br>
                <code>&amp; ([scriptblock]::Create((irm http://&lt;콘솔&gt;/install.ps1))) '&lt;토큰&gt;'</code></li>
              <li>설치가 끝나면 <a href='refresh'>새로 고침</a>을 누릅니다. 할당된 기기가 Device Manager에 <i>이름 · DroidPier</i>로 표시됩니다.</li>
            </ol>
            </body></html>
        """.trimIndent()
    }

    private fun onLink(target: String) {
        when (target) {
            "refresh" -> service.restart()
            "settings" -> ActionManager.getInstance().getAction("DroidPier.Settings")?.let { action ->
                ActionManager.getInstance().tryToExecute(action, null, this, "DroidPierToolWindow", true)
            }
        }
    }

    private fun selectedDevice(): DeviceRow? = table.selectedRow.takeIf { it >= 0 }?.let { model.row(table.convertRowIndexToModel(it)) }

    private fun runCommand(command: Command, device: RemoteDevice) {
        val op = when (command) {
            Command.START -> PendingOp.STARTING
            Command.STOP -> PendingOp.STOPPING
            Command.CONNECT -> PendingOp.CONNECTING
            Command.DISCONNECT -> PendingOp.DISCONNECTING
        }
        cs.launch {
            try {
                service.withPending(device.name, op) { service.run(command, device.name) }
            } catch (e: CliException) {
                NotificationGroupManager.getInstance().getNotificationGroup(DroidPierService.NOTIFICATION_GROUP)
                    .createNotification("DroidPier", "${device.name} ${command.label} 실패: ${e.message}", NotificationType.ERROR)
                    .notify(project)
            }
        }
    }

    override fun dispose() {
        cs.cancel()
    }

    private inner class DeviceCommandAction(private val command: Command, icon: javax.swing.Icon) :
        DumbAwareAction(command.label, "선택한 DroidPier 기기 ${command.label}", icon) {
        override fun update(e: AnActionEvent) {
            val row = selectedDevice()
            val remote = row?.remote
            e.presentation.isEnabled = remote != null && row.pending == null && when (command) {
                Command.START -> remote.kind == DeviceKind.AVD && remote.state in setOf(RemoteState.STOPPED, RemoteState.ERROR, RemoteState.UNKNOWN)
                Command.STOP -> remote.kind == DeviceKind.AVD && remote.state in setOf(RemoteState.RUNNING, RemoteState.STARTING, RemoteState.ERROR)
                Command.CONNECT -> !remote.connected && (remote.kind != DeviceKind.AVD || remote.state == RemoteState.RUNNING)
                Command.DISCONNECT -> remote.connected
            }
        }

        override fun actionPerformed(e: AnActionEvent) {
            selectedDevice()?.let { runCommand(command, it.remote) }
        }

        override fun getActionUpdateThread() = ActionUpdateThread.EDT
    }

    private inner class ScreenAction : DumbAwareAction(
        "화면 보기",
        "scrcpy가 있으면 별도 창으로 화면을 보고, 없으면 실기기 방식 연결(Studio 미러링)을 안내합니다",
        AllIcons.Actions.Preview,
    ) {
        override fun update(e: AnActionEvent) {
            val remote = selectedDevice()?.remote
            e.presentation.isEnabled = remote != null && remote.connected && remote.serial.isNotBlank()
        }

        override fun actionPerformed(e: AnActionEvent) {
            selectedDevice()?.let { ScreenViewer.show(project, it.remote, cs) }
        }

        override fun getActionUpdateThread() = ActionUpdateThread.EDT
    }

    companion object {
        private const val CARD_DEVICES = "devices"
        private const val CARD_HELP = "help"

        private fun esc(text: String) = text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
    }
}

private data class DeviceRow(val remote: RemoteDevice, val agentRunning: Boolean, val pending: PendingOp?) {
    val name get() = remote.name
    val view = DeviceViews.compute(remote, agentRunning, if (remote.connected) AdbState.ONLINE else null, pending)
}

private class DeviceTableModel : AbstractTableModel() {
    private var rows: List<DeviceRow> = emptyList()

    fun update(snapshot: Snapshot, pending: Map<String, PendingOp>) {
        rows = snapshot.devices.map { DeviceRow(it, snapshot.agentRunning, pending[it.name]) }
        fireTableDataChanged()
    }

    fun row(index: Int) = rows.getOrNull(index)

    fun indexOf(name: String) = rows.indexOfFirst { it.name == name }

    override fun getRowCount() = rows.size

    override fun getColumnCount() = COLUMNS.size

    override fun getColumnName(column: Int) = COLUMNS[column]

    override fun getValueAt(rowIndex: Int, columnIndex: Int): Any {
        val row = rows[rowIndex]
        val remote = row.remote
        return when (columnIndex) {
            0 -> remote.name
            1 -> DeviceViews.kindLabel(remote.kind) + (remote.api?.let { " · API $it" } ?: "")
            2 -> row.view.status + (row.view.problem?.let { " — ${it.message}" } ?: "")
            else -> remote.serial.ifBlank { "—" }
        }
    }

    companion object {
        private val COLUMNS = arrayOf("기기", "종류", "상태", "adb 시리얼")
    }
}
