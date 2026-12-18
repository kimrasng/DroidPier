package com.droidpier.studio.cli

import java.nio.file.Files
import java.nio.file.InvalidPathException
import java.nio.file.Path
import java.nio.file.Paths

/** Result of looking for the `remote-android` executable. */
data class CliLocation(
    val path: Path?,
    /** Every location that was checked, in order, for error messages. */
    val tried: List<Path>,
    /** True when the user configured the path, so only that path was checked. */
    val fromOverride: Boolean,
)

/**
 * Finds `remote-android` where the web console installer puts it, then on PATH. Android Studio started from the
 * Dock or Start menu does not inherit the login shell PATH, so the installer locations are checked first.
 */
class CliLocator(
    private val env: (String) -> String? = System::getenv,
    private val home: String = System.getProperty("user.home"),
    private val isWindows: Boolean = System.getProperty("os.name").startsWith("Windows", ignoreCase = true),
    private val isExecutable: (Path) -> Boolean = { Files.isRegularFile(it) && Files.isExecutable(it) },
) {
    fun locate(override: String? = null): CliLocation {
        val configured = override?.trim().orEmpty().ifEmpty { env(ENV_OVERRIDE)?.trim().orEmpty() }
        if (configured.isNotEmpty()) {
            val path = toPath(expandHome(configured))
            val tried = listOfNotNull(path)
            return CliLocation(path?.takeIf(isExecutable), tried, fromOverride = true)
        }
        val candidates = candidates()
        return CliLocation(candidates.firstOrNull(isExecutable), candidates, fromOverride = false)
    }

    fun candidates(): List<Path> {
        val result = LinkedHashSet<Path>()
        val exe = if (isWindows) "remote-android.exe" else "remote-android"
        if (isWindows) {
            env("LOCALAPPDATA")?.takeIf { it.isNotBlank() }?.let { local ->
                toPath(local, "Programs", "remote-android", exe)?.let(result::add)
            }
        }
        toPath(home, ".local", "bin", exe)?.let(result::add)
        result += pathCandidates(exe)
        return result.toList()
    }

    /** Finds another tool, such as `scrcpy`, on PATH and in common install locations. */
    fun findTool(name: String): Path? = pathCandidates(if (isWindows) "$name.exe" else name).firstOrNull(isExecutable)

    private fun pathCandidates(exe: String): List<Path> {
        val result = LinkedHashSet<Path>()
        val separator = if (isWindows) ';' else ':'
        env("PATH").orEmpty().split(separator).map { it.trim().removeSurrounding("\"") }.filter { it.isNotEmpty() }
            .forEach { dir -> toPath(expandHome(dir), exe)?.let(result::add) }
        if (!isWindows) {
            // Common locations missing from the PATH of GUI apps on macOS.
            listOf("/opt/homebrew/bin", "/usr/local/bin").forEach { dir -> toPath(dir, exe)?.let(result::add) }
        }
        return result.toList()
    }

    private fun expandHome(value: String): String = when {
        value == "~" -> home
        value.startsWith("~/") || value.startsWith("~\\") -> home + value.substring(1)
        else -> value
    }

    private fun toPath(first: String, vararg more: String): Path? = try {
        Paths.get(first, *more).normalize()
    } catch (_: InvalidPathException) {
        null
    }

    companion object {
        /** Environment override, mainly for development and tests. The settings page takes precedence. */
        const val ENV_OVERRIDE = "DROIDPIER_CLI"
    }
}
