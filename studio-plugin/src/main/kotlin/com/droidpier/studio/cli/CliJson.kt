package com.droidpier.studio.cli

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject

class CliFormatException(message: String, cause: Throwable? = null) : Exception(message, cause)

/**
 * Parses the CLI JSON contract with the platform's kotlinx.serialization tree API, so the plugin needs no
 * serialization compiler plugin and tolerates fields added by newer CLI versions.
 */
object CliJson {
    const val SUPPORTED_VERSION = 1

    private val json = Json { isLenient = true }

    fun parseSnapshot(text: String): Snapshot {
        val root = parseObject(text) ?: throw CliFormatException("JSON 객체가 아닙니다: ${preview(text)}")
        if ("error" in root && "devices" !in root) {
            throw CliFormatException("오류 응답입니다: ${root.string("error")}")
        }
        val version = root.int("version") ?: throw CliFormatException("version 필드가 없습니다.")
        val devices = root["devices"]?.takeUnless { it is JsonNull }
            ?.let { element ->
                runCatching { element.jsonArray }.getOrElse { throw CliFormatException("devices가 배열이 아닙니다.", it) }
            }
            ?.mapNotNull { (it as? JsonObject)?.let(::parseDevice) }
            ?: throw CliFormatException("devices 필드가 없습니다.")
        val agent = root["agent"] as? JsonObject
        return Snapshot(
            version = version,
            server = root.string("server"),
            user = root.string("user"),
            agentRunning = agent?.bool("running") ?: false,
            devices = devices,
        )
    }

    fun parseError(text: String): CliError? {
        // The error object may be preceded by other output or pretty-printed; the last one wins.
        val objects = text.lines().asReversed().asSequence().mapNotNull(::parseObject) + sequenceOf(parseObject(text))
        return objects.filterNotNull()
            .firstOrNull { "error" in it || "code" in it }
            ?.let { CliError(it.string("error"), it.string("code")) }
    }

    private fun parseDevice(obj: JsonObject): RemoteDevice? {
        val name = obj.string("name").ifBlank { return null }
        return RemoteDevice(
            name = name,
            kind = when (obj.string("kind").lowercase()) {
                "avd" -> DeviceKind.AVD
                "phone" -> DeviceKind.PHONE
                else -> DeviceKind.UNKNOWN
            },
            state = when (obj.string("state").lowercase()) {
                "running" -> RemoteState.RUNNING
                "stopped" -> RemoteState.STOPPED
                "starting" -> RemoteState.STARTING
                "stopping" -> RemoteState.STOPPING
                "error" -> RemoteState.ERROR
                else -> RemoteState.UNKNOWN
            },
            connected = obj.bool("connected") ?: false,
            serial = obj.string("serial"),
            api = obj.int("api")?.takeIf { it > 0 },
            image = obj.string("image"),
            model = obj.string("model"),
            message = obj.string("message"),
        )
    }

    private fun parseObject(text: String): JsonObject? {
        val trimmed = text.trim()
        if (!trimmed.startsWith("{")) return null
        return runCatching { json.parseToJsonElement(trimmed).jsonObject }.getOrNull()
    }

    private fun JsonObject.primitive(key: String): JsonPrimitive? = get(key) as? JsonPrimitive

    private fun JsonObject.string(key: String): String {
        val p = primitive(key) ?: return ""
        return if (p is JsonNull) "" else p.content
    }

    private fun JsonObject.int(key: String): Int? = primitive(key)?.intOrNull

    private fun JsonObject.bool(key: String): Boolean? = primitive(key)?.booleanOrNull

    private fun preview(text: String): String {
        val line = text.trim().lineSequence().firstOrNull().orEmpty()
        return if (line.length > 120) line.take(120) + "…" else line
    }
}
