package com.droidpier.studio.provisioner

import com.android.sdklib.deviceprovisioner.DeviceProvisionerPlugin
import com.android.tools.idea.deviceprovisioner.DeviceProvisionerFactory
import com.droidpier.studio.service.DroidPierService
import com.intellij.openapi.project.Project
import kotlinx.coroutines.CoroutineScope

/**
 * Registers DroidPier devices with Android Studio's device provisioner, the same extension point Firebase Device
 * Streaming uses, so they show up in Device Manager and the run target list.
 */
class DroidPierProvisionerFactory : DeviceProvisionerFactory {
    override val isEnabled: Boolean
        get() = true

    override fun create(coroutineScope: CoroutineScope, project: Project): DeviceProvisionerPlugin =
        DroidPierProvisionerPlugin(coroutineScope, project, DroidPierService.getInstance())
}
