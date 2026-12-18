package com.droidpier.studio.settings

import com.droidpier.studio.cli.CliLocator
import com.droidpier.studio.service.DroidPierService
import com.intellij.openapi.fileChooser.FileChooserDescriptorFactory
import com.intellij.openapi.options.BoundConfigurable
import com.intellij.openapi.ui.DialogPanel
import com.intellij.ui.dsl.builder.AlignX
import com.intellij.ui.dsl.builder.bindText
import com.intellij.ui.dsl.builder.panel

class DroidPierConfigurable : BoundConfigurable("DroidPier") {
    private val settings = DroidPierSettings.getInstance()

    override fun createPanel(): DialogPanel {
        val detected = CliLocator().locate(null).path?.toString() ?: "찾지 못함"
        return panel {
            row("remote-android 경로:") {
                textFieldWithBrowseButton(
                    FileChooserDescriptorFactory.createSingleFileNoJarsDescriptor().withTitle("remote-android 선택"),
                )
                    .bindText(settings::cliPath)
                    .align(AlignX.FILL)
                    .comment("비워 두면 자동으로 찾습니다. 현재 자동 감지: $detected")
            }
            row {
                comment(
                    "자동 감지 순서: ~/.local/bin/remote-android, %LOCALAPPDATA%\\Programs\\remote-android\\remote-android.exe, PATH. " +
                        "remote-android는 웹 콘솔의 내 계정 → 노트북 연결에서 받은 설치 명령으로 설치합니다.",
                )
            }
        }
    }

    override fun apply() {
        super.apply()
        DroidPierService.getInstance().restart()
    }
}
