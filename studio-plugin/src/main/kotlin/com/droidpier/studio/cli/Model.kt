package com.droidpier.studio.cli

enum class DeviceKind { AVD, PHONE, UNKNOWN }

enum class RemoteState { RUNNING, STOPPED, STARTING, STOPPING, ERROR, UNKNOWN }

/** One assigned device as reported by `remote-android devices --json`. */
data class RemoteDevice(
    val name: String,
    val kind: DeviceKind,
    val state: RemoteState,
    val connected: Boolean,
    val serial: String = "",
    val api: Int? = null,
    val image: String = "",
    val model: String = "",
    val message: String = "",
)

data class Snapshot(
    val version: Int,
    val server: String,
    val user: String,
    val agentRunning: Boolean,
    val devices: List<RemoteDevice>,
)

/** The `{"error": …, "code": …}` object the CLI prints on failure. */
data class CliError(val message: String, val code: String)
