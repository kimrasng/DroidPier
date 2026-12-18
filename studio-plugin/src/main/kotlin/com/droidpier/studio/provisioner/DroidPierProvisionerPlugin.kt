package com.droidpier.studio.provisioner

import com.android.adblib.ConnectedDevice
import com.android.adblib.serialNumber
import com.android.sdklib.deviceprovisioner.DeviceHandle
import com.android.sdklib.deviceprovisioner.DeviceProvisionerPlugin
import com.droidpier.studio.service.DroidPierService
import com.droidpier.studio.service.DroidPierStatus
import com.droidpier.studio.service.snapshot
import com.intellij.openapi.project.Project
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.time.Duration.Companion.seconds

/**
 * Lists every device assigned to this laptop, and claims adb devices whose serial matches one of them before the
 * local emulator (priority 100) and Device Streaming (120) plugins do.
 */
class DroidPierProvisionerPlugin(
    private val scope: CoroutineScope,
    @Suppress("unused") private val project: Project,
    private val service: DroidPierService,
) : DeviceProvisionerPlugin {
    override val priority: Int = PRIORITY

    private val mutex = Mutex()
    private val handles = LinkedHashMap<String, DroidPierDeviceHandle>()
    private val _devices = MutableStateFlow<List<DeviceHandle>>(emptyList())

    override val devices: StateFlow<List<DeviceHandle>> = _devices.asStateFlow()

    init {
        scope.launch { service.status.collect { sync(it) } }
    }

    override suspend fun claim(device: ConnectedDevice): DeviceHandle? {
        val serial = device.serialNumber
        if (service.status.value is DroidPierStatus.Loading) {
            withTimeoutOrNull(5.seconds) { service.status.first { it !is DroidPierStatus.Loading } }
            sync(service.status.value)
        }
        find(serial)?.let { return it.attach(device) }
        // The agent may have connected a device before the CLI reported its serial; ask once more.
        if (mayBeDroidPier(serial) && mutex.withLock { handles.values.any { !it.isAttached } }) {
            withTimeoutOrNull(4.seconds) { service.refreshNow() }
            sync(service.status.value)
            find(serial)?.let { return it.attach(device) }
        }
        return null
    }

    private suspend fun find(serial: String): DroidPierDeviceHandle? = mutex.withLock {
        handles.values.firstOrNull { it.remote.serial.isNotEmpty() && it.remote.serial == serial }
    }

    private suspend fun sync(status: DroidPierStatus) = mutex.withLock {
        val snapshot = status.snapshot
        val remotes = snapshot?.devices.orEmpty()
        val names = remotes.mapTo(HashSet()) { it.name }
        val removed = handles.keys.filter { it !in names }
        removed.forEach { handles.remove(it)?.close() }
        var added = removed.isNotEmpty()
        for (remote in remotes) {
            val existing = handles[remote.name]
            if (existing != null) {
                existing.update(remote, snapshot!!.agentRunning)
            } else {
                handles[remote.name] = DroidPierDeviceHandle(scope, remote, snapshot!!.agentRunning, service)
                added = true
            }
        }
        if (added) _devices.value = handles.values.toList()
    }

    companion object {
        const val PRIORITY = 150

        /** Serials of tunnelled devices: `emulator-55xx` for AVDs and `host:port` for phones. */
        fun mayBeDroidPier(serial: String) = serial.startsWith("emulator-") || ':' in serial
    }
}
