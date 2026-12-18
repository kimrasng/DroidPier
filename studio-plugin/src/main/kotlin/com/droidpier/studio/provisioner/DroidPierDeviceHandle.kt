package com.droidpier.studio.provisioner

import com.android.adblib.ConnectedDevice
import com.android.adblib.deviceProperties
import com.android.adblib.scope
import com.android.sdklib.AndroidVersion
import com.android.sdklib.deviceprovisioner.ActivationAction
import com.android.sdklib.deviceprovisioner.ConnectionType
import com.android.sdklib.deviceprovisioner.DeactivationAction
import com.android.sdklib.deviceprovisioner.DeviceAction
import com.android.sdklib.deviceprovisioner.DeviceActionException
import com.android.sdklib.deviceprovisioner.DeviceError
import com.android.sdklib.deviceprovisioner.DeviceHandle
import com.android.sdklib.deviceprovisioner.DeviceId
import com.android.sdklib.deviceprovisioner.DeviceProperties
import com.android.sdklib.deviceprovisioner.DeviceState
import com.android.sdklib.deviceprovisioner.DeviceType
import com.android.tools.idea.deviceprovisioner.StudioDefaultDeviceActionPresentation
import com.droidpier.studio.cli.CliException
import com.droidpier.studio.cli.DeviceKind
import com.droidpier.studio.cli.RemoteDevice
import com.droidpier.studio.model.AdbState
import com.droidpier.studio.model.Command
import com.droidpier.studio.model.DeviceView
import com.droidpier.studio.model.DeviceViews
import com.droidpier.studio.model.PendingOp
import com.droidpier.studio.model.Severity
import com.droidpier.studio.service.DroidPierService
import com.intellij.openapi.diagnostic.thisLogger
import icons.StudioIcons
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import com.android.adblib.DeviceState as AdbDeviceState

/**
 * One assigned DroidPier device. It is always listed; while the remote device is reachable through the local adb
 * server it is [DeviceState.Connected] to that adb device, so run configurations can target it.
 */
class DroidPierDeviceHandle(
    parentScope: CoroutineScope,
    initial: RemoteDevice,
    agentRunning: Boolean,
    private val service: DroidPierService,
) : DeviceHandle {
    private data class Attached(val device: ConnectedDevice, val adb: AdbState, val props: Map<String, String>)

    private data class Inputs(
        val remote: RemoteDevice,
        val agentRunning: Boolean,
        val attached: Attached?,
        val pending: PendingOp? = null,
    )

    val name: String = initial.name

    override val id = DeviceId(PLUGIN_ID, false, name)

    override val scope: CoroutineScope =
        CoroutineScope(parentScope.coroutineContext + SupervisorJob(parentScope.coroutineContext.job))

    private val inputs = MutableStateFlow(Inputs(initial, agentRunning, null))

    /** [inputs] plus the command in progress for this device, which the service tracks. */
    private val combined: StateFlow<Inputs> = combine(inputs, service.pending) { i, pending -> i.copy(pending = pending[name]) }
        .stateIn(scope, SharingStarted.Eagerly, inputs.value.copy(pending = service.pending.value[name]))

    val remote: RemoteDevice
        get() = inputs.value.remote

    val isAttached: Boolean
        get() = inputs.value.attached != null

    val view: StateFlow<DeviceView> =
        combined.map(::computeView).stateIn(scope, SharingStarted.Eagerly, computeView(combined.value))

    override val stateFlow: StateFlow<DeviceState> =
        combined.map(::toDeviceState).stateIn(scope, SharingStarted.Eagerly, toDeviceState(combined.value))

    override val activationAction: ActivationAction = object : ActivationAction {
        override val presentation = view.map { presentation(it.activation.label, it.activation.enabled, true) }
            .stateIn(scope, SharingStarted.Eagerly, presentation(view.value.activation.label, view.value.activation.enabled, true))

        override suspend fun activate() = this@DroidPierDeviceHandle.activate()
    }

    override val deactivationAction: DeactivationAction = object : DeactivationAction {
        override val presentation = view.map { presentation(it.deactivation.label, it.deactivation.enabled, false) }
            .stateIn(scope, SharingStarted.Eagerly, presentation(view.value.deactivation.label, view.value.deactivation.enabled, false))

        override suspend fun deactivate() = this@DroidPierDeviceHandle.deactivate()
    }

    fun update(remote: RemoteDevice, agentRunning: Boolean) {
        inputs.update { it.copy(remote = remote, agentRunning = agentRunning) }
    }

    /** Binds this handle to the adb device with the serial the CLI reported, until that device disconnects. */
    fun attach(device: ConnectedDevice): DeviceHandle {
        inputs.update { it.copy(attached = Attached(device, adbState(device.deviceInfoFlow.value.deviceState), emptyMap())) }
        device.scope.launch {
            try {
                device.deviceInfoFlow.collect { info ->
                    val state = adbState(info.deviceState)
                    var props = inputs.value.attached?.takeIf { it.device === device }?.props.orEmpty()
                    if (state == AdbState.ONLINE && props.isEmpty()) props = readProperties(device)
                    inputs.update { current ->
                        if (current.attached?.device === device) current.copy(attached = Attached(device, state, props)) else current
                    }
                }
            } finally {
                inputs.update { if (it.attached?.device === device) it.copy(attached = null) else it }
            }
        }
        return this
    }

    fun close() {
        scope.cancel()
    }

    /** Play button: starts a stopped AVD, then asks the agent to connect, and waits for the adb device. */
    suspend fun activate() {
        val remote = remote
        val commands = DeviceViews.activationCommands(remote)
        if (commands.isEmpty()) return
        val starting = Command.START in commands
        if (starting) {
            withPending(PendingOp.STARTING) {
                try {
                    service.run(Command.START, name)
                } catch (e: CliException) {
                    throw DeviceActionException(message(Command.START, e), e)
                }
            }
        }
        withPending(PendingOp.CONNECTING) {
            var failure: CliException? = null
            if (Command.CONNECT in commands) {
                try {
                    service.run(Command.CONNECT, name)
                } catch (e: CliException) {
                    if (e is CliException.Failed && e.code in FATAL_CONNECT_CODES) {
                        throw DeviceActionException(message(Command.CONNECT, e), e)
                    }
                    // `connect` may fail while the agent is already connecting; waiting below decides.
                    failure = e
                }
            }
            if (!awaitAttached(if (starting) AVD_BOOT_TIMEOUT else CONNECT_TIMEOUT)) {
                throw DeviceActionException(
                    failure?.let { message(Command.CONNECT, it) }
                        ?: "$name 기기가 adb에 나타나지 않았습니다. DroidPier 창에서 상태를 확인하세요.",
                )
            }
        }
    }

    /** Stop button: stops an AVD on the server, or disconnects a phone. */
    suspend fun deactivate() {
        val command = DeviceViews.deactivationCommand(remote)
        withPending(if (command == Command.STOP) PendingOp.STOPPING else PendingOp.DISCONNECTING) {
            try {
                service.run(command, name)
            } catch (e: CliException) {
                throw DeviceActionException(message(command, e), e)
            }
        }
    }

    private suspend fun <T> withPending(op: PendingOp, block: suspend () -> T): T = service.withPending(name, op, block)

    private suspend fun awaitAttached(timeout: Duration): Boolean {
        if (isAttached) return true
        val poller = scope.launch {
            while (true) {
                delay(3.seconds)
                service.refreshNow()
            }
        }
        try {
            return withTimeoutOrNull(timeout) { inputs.first { it.attached != null } } != null
        } finally {
            poller.cancel()
        }
    }

    private fun computeView(i: Inputs): DeviceView =
        DeviceViews.compute(i.remote, i.agentRunning, i.attached?.adb, i.pending)

    private fun toDeviceState(i: Inputs): DeviceState {
        val view = computeView(i)
        val properties = properties(i)
        val error = view.problem?.let { DroidPierDeviceError(it.severity.toDeviceSeverity(), it.message) }
        val attached = i.attached
        return if (attached != null) {
            DeviceState.Connected(
                properties = properties,
                isTransitioning = view.transitioning,
                isReady = view.ready,
                status = view.status,
                connectedDevice = attached.device,
                reservation = null,
                error = error,
            )
        } else {
            DeviceState.Disconnected(
                properties = properties,
                isTransitioning = view.transitioning,
                status = view.status,
                reservation = null,
                error = error,
            )
        }
    }

    private fun properties(i: Inputs): DeviceProperties {
        val remote = i.remote
        val deviceProps = i.attached?.props.orEmpty()
        val serial = remote.serial.ifBlank { i.attached?.device?.deviceInfoFlow?.value?.serialNumber.orEmpty() }
        val base = DeviceProperties.build {
            if (deviceProps.isNotEmpty()) readCommonProperties(deviceProps)
            if (model.isNullOrBlank()) model = remote.model.ifBlank { remote.name }
            if (androidVersion == null) remote.api?.let { androidVersion = AndroidVersion(it, null) }
            isVirtual = remote.kind == DeviceKind.AVD
            // Not a local emulator: Studio mirrors the screen like a remote physical device.
            emulatorType = null
            isRemote = true
            if (deviceType == null) deviceType = DeviceType.HANDHELD
            connectionType = ConnectionType.NETWORK
            icon = if (remote.kind == DeviceKind.AVD) StudioIcons.DeviceExplorer.VIRTUAL_DEVICE_PHONE
            else StudioIcons.DeviceExplorer.PHYSICAL_DEVICE_PHONE
            populateDeviceInfoProto(PLUGIN_ID, serial, deviceProps, CONNECTION_ID)
        }
        return DroidPierDeviceProperties(base, DeviceViews.title(remote.name))
    }

    private fun presentation(label: String, enabled: Boolean, activation: Boolean): DeviceAction.Presentation {
        val defaults = StudioDefaultDeviceActionPresentation
        val icon = if (activation) defaults.activationAction.icon else defaults.deactivationAction.icon
        return DeviceAction.Presentation(label, icon, enabled, "$name $label")
    }

    private fun message(command: Command, e: CliException) = "$name ${command.label} 실패: ${e.message}"

    private suspend fun readProperties(device: ConnectedDevice): Map<String, String> = try {
        withTimeoutOrNull(10.seconds) { device.deviceProperties().allReadonly() }.orEmpty()
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        thisLogger().info("Could not read properties of ${device.deviceInfoFlow.value.serialNumber}: ${e.message}")
        emptyMap()
    }

    override fun toString() = "DroidPierDeviceHandle($name)"

    companion object {
        const val PLUGIN_ID = "DroidPier"
        private const val CONNECTION_ID = "droidpier"
        private val AVD_BOOT_TIMEOUT = 240.seconds
        private val CONNECT_TIMEOUT = 60.seconds

        /** Connect errors waiting cannot fix. */
        private val FATAL_CONNECT_CODES = setOf("agent_not_running", "not_found", "forbidden", "invalid", "cli_missing")

        fun adbState(state: AdbDeviceState): AdbState = when (state) {
            AdbDeviceState.ONLINE -> AdbState.ONLINE
            AdbDeviceState.OFFLINE -> AdbState.OFFLINE
            AdbDeviceState.UNAUTHORIZED -> AdbState.UNAUTHORIZED
            else -> AdbState.OTHER
        }

        private fun Severity.toDeviceSeverity() = when (this) {
            Severity.INFO -> DeviceError.Severity.INFO
            Severity.WARNING -> DeviceError.Severity.WARNING
            Severity.ERROR -> DeviceError.Severity.ERROR
        }
    }
}

private data class DroidPierDeviceError(override val severity: DeviceError.Severity, override val message: String) :
    DeviceError

/** Keeps the device's real properties but shows it as "NAME · DroidPier" everywhere Studio lists devices. */
private class DroidPierDeviceProperties(private val base: DeviceProperties, override val title: String) :
    DeviceProperties by base
