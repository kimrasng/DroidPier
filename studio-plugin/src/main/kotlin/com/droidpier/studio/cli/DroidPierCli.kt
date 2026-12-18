package com.droidpier.studio.cli

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runInterruptible
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.IOException
import java.nio.file.Path
import java.util.concurrent.TimeUnit

/** A CLI failure, classified so the UI can tell the user what to do. */
sealed class CliException(message: String, cause: Throwable? = null) : Exception(message, cause) {
    /** The laptop has not been linked with `join` (or was unlinked). */
    class NotLinked(message: String) : CliException(message)

    /** The installed CLI predates the JSON contract. */
    class Outdated(message: String) : CliException(message)

    /** The CLI reported an error, or could not be run. */
    class Failed(val code: String, message: String, cause: Throwable? = null) : CliException(message, cause)
}

data class CliOutput(val exitCode: Int, val stdout: String, val stderr: String)

/** One line of `devices --json --watch`. */
sealed interface WatchEvent {
    data class Update(val snapshot: Snapshot) : WatchEvent

    /** A transient error line such as `offline`; the CLI keeps watching. */
    data class Problem(val error: CliException) : WatchEvent
}

/** Runs `remote-android` subcommands of the JSON contract. Every call runs off the EDT on [Dispatchers.IO]. */
class DroidPierCli(val executable: Path) {
    suspend fun snapshot(timeoutMillis: Long = 30_000): Snapshot {
        val out = run(listOf("devices", "--json"), timeoutMillis)
        if (out.exitCode != 0) throw classify(out)
        val line = out.stdout.lineSequence().map { it.trim() }.lastOrNull { it.startsWith("{") }
            ?: throw outdated(out)
        return parseOrOutdated(line)
    }

    /** Runs `device <verb> NAME [extra…] --json`, e.g. start, stop, connect, disconnect. */
    suspend fun device(verb: String, name: String, extra: List<String> = emptyList(), timeoutMillis: Long = 5 * 60_000): CliOutput {
        val out = run(listOf("device", verb, name) + extra + "--json", timeoutMillis)
        if (out.exitCode != 0) throw classify(out)
        return out
    }

    /**
     * Streams `devices --json --watch` snapshots and transient error lines. Cancelling the collector closes the
     * CLI's stdin and terminates it. The flow fails with [CliException] when the process exits or the laptop is
     * no longer linked.
     */
    fun watch(): Flow<WatchEvent> = channelFlow {
        val process = start(listOf("devices", "--json", "--watch"))
        val stderr = async(Dispatchers.IO) { readQuietly { process.errorStream.readBytes().decodeToString() } }
        launch(Dispatchers.IO) {
            val lines = StringBuilder()
            var lastProblem: CliException? = null
            try {
                process.inputStream.bufferedReader().useLines { seq ->
                    for (raw in seq) {
                        val line = raw.trim()
                        if (line.isEmpty()) continue
                        if (!line.startsWith("{")) {
                            if (lines.length < 4096) lines.appendLine(line)
                            continue
                        }
                        val error = CliJson.parseError(line)?.takeIf { "\"devices\"" !in line }
                        if (error != null) {
                            val classified = classify(error)
                            if (classified is CliException.NotLinked) throw classified
                            lastProblem = classified
                            send(WatchEvent.Problem(classified))
                            continue
                        }
                        send(WatchEvent.Update(parseOrOutdated(line)))
                    }
                }
            } catch (e: IOException) {
                ensureActive()
                throw CliException.Failed("io", "remote-android 출력을 읽지 못했습니다: ${e.message}", e)
            }
            ensureActive()
            val code = runInterruptible { process.waitFor() }
            ensureActive()
            val out = CliOutput(code, lines.toString(), stderr.await())
            val problem = lastProblem
            throw when {
                code == 0 -> CliException.Failed("watch_ended", "remote-android 감시가 종료되었습니다.")
                problem != null && out.stdout.isBlank() && out.stderr.isBlank() -> problem
                else -> classify(out)
            }
        }
        awaitClose {
            runCatching { process.outputStream.close() }
            process.destroy()
            if (!process.waitFor(2, TimeUnit.SECONDS)) process.destroyForcibly()
        }
    }

    suspend fun run(args: List<String>, timeoutMillis: Long): CliOutput = withContext(Dispatchers.IO) {
        val process = start(args)
        try {
            runCatching { process.outputStream.close() }
            coroutineScope {
                val stdout = async { readQuietly { process.inputStream.readBytes().decodeToString() } }
                val stderr = async { readQuietly { process.errorStream.readBytes().decodeToString() } }
                val code = withTimeoutOrNull(timeoutMillis) { runInterruptible { process.waitFor() } }
                if (code == null) {
                    process.destroyForcibly()
                    throw CliException.Failed(
                        "timeout",
                        "remote-android ${args.joinToString(" ")} 명령이 ${timeoutMillis / 1000}초 안에 끝나지 않았습니다.",
                    )
                }
                CliOutput(code, stdout.await(), stderr.await())
            }
        } finally {
            if (process.isAlive) process.destroyForcibly()
        }
    }

    private fun start(args: List<String>): Process = try {
        ProcessBuilder(listOf(executable.toString()) + args)
            .apply { environment()["NO_COLOR"] = "1" }
            .start()
    } catch (e: IOException) {
        throw CliException.Failed("exec", "remote-android를 실행할 수 없습니다: ${e.message}", e)
    }

    private fun parseOrOutdated(line: String): Snapshot = try {
        CliJson.parseSnapshot(line)
    } catch (e: CliFormatException) {
        throw CliException.Outdated("remote-android 응답을 해석할 수 없습니다 (${e.message}). CLI를 업데이트하세요.")
    }

    private fun outdated(out: CliOutput) = CliException.Outdated(
        "설치된 remote-android가 JSON 출력을 지원하지 않습니다. 웹 콘솔의 설치 명령을 다시 실행해 업데이트하세요." +
            firstLine(out.stderr.ifBlank { out.stdout }).let { if (it.isEmpty()) "" else " ($it)" },
    )

    private fun classify(out: CliOutput): CliException {
        CliJson.parseError(out.stdout)?.let { return classify(it) }
        CliJson.parseError(out.stderr)?.let { return classify(it) }
        val text = (out.stderr + "\n" + out.stdout).lowercase()
        if (OUTDATED_HINTS.any { it in text }) return outdated(out)
        val detail = firstLine(out.stderr.ifBlank { out.stdout }).ifEmpty { "종료 코드 ${out.exitCode}" }
        return CliException.Failed("exit_${out.exitCode}", detail)
    }

    private fun classify(error: CliError): CliException = when (error.code) {
        "not_linked" -> CliException.NotLinked(error.message.ifBlank { "이 노트북은 웹 콘솔에 연결되어 있지 않습니다." })
        "unauthorized" -> CliException.NotLinked(error.message.ifBlank { "웹 콘솔이 이 노트북의 연결을 해제했습니다. 설치 명령을 다시 실행하세요." })
        else -> CliException.Failed(error.code, error.message.ifBlank { error.code })
    }

    private inline fun readQuietly(block: () -> String): String = try {
        block()
    } catch (_: IOException) {
        ""
    }

    private fun firstLine(text: String): String = text.lineSequence().map { it.trim() }.firstOrNull { it.isNotEmpty() }
        ?.let { if (it.length > 200) it.take(200) + "…" else it }.orEmpty()

    companion object {
        private val OUTDATED_HINTS = listOf(
            "unknown command", "unknown subcommand", "flag provided but not defined", "unknown flag", "usage:",
        )
    }
}
