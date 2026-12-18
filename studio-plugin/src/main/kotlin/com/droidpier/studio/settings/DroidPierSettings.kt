package com.droidpier.studio.settings

import com.intellij.openapi.components.BaseState
import com.intellij.openapi.components.Service
import com.intellij.openapi.components.SimplePersistentStateComponent
import com.intellij.openapi.components.State
import com.intellij.openapi.components.Storage
import com.intellij.openapi.components.service

class DroidPierSettingsState : BaseState() {
    /** Absolute path of `remote-android`; empty means auto-detect. */
    var cliPath by string("")
}

@Service(Service.Level.APP)
@State(name = "DroidPierSettings", storages = [Storage("droidpier.xml")])
class DroidPierSettings : SimplePersistentStateComponent<DroidPierSettingsState>(DroidPierSettingsState()) {
    var cliPath: String
        get() = state.cliPath.orEmpty()
        set(value) {
            state.cliPath = value.trim()
        }

    companion object {
        fun getInstance(): DroidPierSettings = service()
    }
}
