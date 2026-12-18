package com.droidpier.studio.cli

import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Assume.assumeFalse
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.nio.file.Path

/** Runs [DroidPierCli] against shell scripts that stand in for `remote-android`. */
class DroidPierCliTest {
    @get:Rule
    val temp = TemporaryFolder()

    @Before
    fun unixOnly() {
        assumeFalse(System.getProperty("os.name").startsWith("Windows"))
    }

    private fun script(body: String): Path {
        val file = temp.newFile("remote-android-${System.nanoTime()}")
        file.writeText("#!/bin/sh\n$body\n")
        file.setExecutable(true)
        return file.toPath()
    }

    private val snapshotJson =
        """{"version":1,"server":"http://s","user":"u","agent":{"running":true},"devices":[{"name":"dev35","kind":"avd","state":"running","connected":true,"serial":"emulator-5584","api":35}]}"""

    @Test
    fun readsSnapshotAndPassesArguments() = runBlocking {
        val args = File(temp.root, "args")
        val cli = DroidPierCli(script("echo \"$@\" > '${args.path}'\necho 'starting…' >&2\necho '$snapshotJson'"))
        val snapshot = cli.snapshot()
        assertEquals("devices --json", args.readText().trim())
        assertEquals("emulator-5584", snapshot.devices.single().serial)
    }

    @Test
    fun notLinkedErrorIsClassified() = runBlocking {
        val cli = DroidPierCli(script("""echo '{"error":"연결되지 않음","code":"not_linked"}'; exit 1"""))
        try {
            cli.snapshot()
            fail("expected NotLinked")
        } catch (e: CliException.NotLinked) {
            assertEquals("연결되지 않음", e.message)
        }
    }

    @Test
    fun errorOnStderrIsClassified() = runBlocking {
        val cli = DroidPierCli(script("""echo '{"error":"없는 기기","code":"not_found"}' >&2; exit 3"""))
        try {
            cli.device("start", "nope")
            fail("expected Failed")
        } catch (e: CliException.Failed) {
            assertEquals("not_found", e.code)
            assertEquals("없는 기기", e.message)
        }
    }

    @Test
    fun oldCliIsOutdated() = runBlocking {
        val unknown = DroidPierCli(script("""echo 'remote-android: unknown command "devices"' >&2; exit 2"""))
        assertOutdated { unknown.snapshot() }
        val table = DroidPierCli(script("echo 'NAME STATE'; echo 'dev35 running'"))
        assertOutdated { table.snapshot() }
    }

    @Test
    fun plainFailureKeepsFirstLine() = runBlocking {
        val cli = DroidPierCli(script("echo 'ssh: connect to host refused' >&2; echo second >&2; exit 255"))
        try {
            cli.snapshot()
            fail("expected Failed")
        } catch (e: CliException.Failed) {
            assertEquals("exit_255", e.code)
            assertEquals("ssh: connect to host refused", e.message)
        }
    }

    @Test
    fun deviceCommandPassesNameAndJson() = runBlocking {
        val args = File(temp.root, "args")
        val cli = DroidPierCli(script("echo \"$@\" > '${args.path}'; echo '{\"ok\":true}'"))
        assertEquals(0, cli.device("connect", "pixel7").exitCode)
        assertEquals("device connect pixel7 --json", args.readText().trim())
    }

    @Test
    fun timeoutKillsTheProcess() = runBlocking {
        val cli = DroidPierCli(script("sleep 30"))
        try {
            cli.run(listOf("devices", "--json"), timeoutMillis = 300)
            fail("expected timeout")
        } catch (e: CliException.Failed) {
            assertEquals("timeout", e.code)
        }
    }

    @Test
    fun watchStreamsSnapshotsAndStopsTheProcessOnCancel() = runBlocking {
        val pidFile = File(temp.root, "pid")
        val cli = DroidPierCli(
            script(
                """
                echo $$ > '${pidFile.path}'
                i=0
                while :; do
                  i=$((i+1))
                  echo ""
                  echo '{"version":1,"server":"http://s","user":"u","agent":{"running":true},"devices":[{"name":"d'${'$'}i'","kind":"avd","state":"stopped"}]}'
                  sleep 0.1
                done
                """.trimIndent(),
            ),
        )
        val snapshots = withTimeout(10_000) { cli.watch().take(3).toList() }
        assertEquals(listOf("d1", "d2", "d3"), snapshots.map { (it as WatchEvent.Update).snapshot.devices.single().name })
        val pid = pidFile.readText().trim().toLong()
        withTimeout(5_000) {
            while (ProcessHandle.of(pid).map { it.isAlive }.orElse(false)) kotlinx.coroutines.delay(50)
        }
        assertFalse("watch process must be terminated", ProcessHandle.of(pid).map { it.isAlive }.orElse(false))
    }

    @Test
    fun watchReportsOfflineAndKeepsGoing() = runBlocking {
        val cli = DroidPierCli(
            script("""echo '{"error":"웹 콘솔에 연결할 수 없습니다","code":"offline"}'; sleep 0.2; echo '$snapshotJson'; sleep 30"""),
        )
        val events = withTimeout(10_000) { cli.watch().take(2).toList() }
        val problem = (events[0] as WatchEvent.Problem).error as CliException.Failed
        assertEquals("offline", problem.code)
        assertEquals("웹 콘솔에 연결할 수 없습니다", problem.message)
        assertEquals("dev35", (events[1] as WatchEvent.Update).snapshot.devices.single().name)
    }

    @Test
    fun watchFailsWithLastErrorWhenTheCliExits() = runBlocking {
        val cli = DroidPierCli(script("""echo '{"error":"오프라인","code":"offline"}'; exit 1"""))
        try {
            withTimeout(5_000) { cli.watch().toList() }
            fail("expected Failed")
        } catch (e: CliException.Failed) {
            assertEquals("offline", e.code)
        }
    }

    @Test
    fun watchEndsWhenUnlinked() = runBlocking {
        val cli = DroidPierCli(script("""echo '$snapshotJson'; echo '{"error":"연결 해제됨","code":"unauthorized"}'; sleep 30"""))
        val seen = mutableListOf<WatchEvent>()
        try {
            withTimeout(5_000) { cli.watch().collect { seen += it } }
            fail("expected NotLinked")
        } catch (e: CliException.NotLinked) {
            assertEquals("연결 해제됨", e.message)
        }
        assertEquals(1, seen.size)
    }

    @Test
    fun deviceCommandPassesExtraArguments() = runBlocking {
        val args = File(temp.root, "args")
        val cli = DroidPierCli(script("echo \"$@\" > '${args.path}'; echo '{\"ok\":true}'"))
        cli.device("connect", "dev35", listOf("--as", "device"))
        assertEquals("device connect dev35 --as device --json", args.readText().trim())
    }

    @Test
    fun watchOnOldCliIsOutdated() = runBlocking {
        val cli = DroidPierCli(script("""echo 'flag provided but not defined: -watch' >&2; exit 2"""))
        assertOutdated { withTimeout(5_000) { cli.watch().toList() } }
    }

    @Test
    fun fakeCliImplementsTheContract() = runBlocking {
        val fake = File("dev/fake-remote-android").absoluteFile
        assumeFalse(!fake.canExecute())
        val state = temp.newFolder("fake-state")
        val cli = cliWithEnv(fake.toPath(), mapOf("FAKE_DROIDPIER_STATE" to state.path))
        val before = cli.snapshot()
        assertEquals(listOf("dev34", "dev35", "pixel7"), before.devices.map { it.name })
        assertEquals(RemoteState.STOPPED, before.devices[0].state)
        cli.device("start", "dev34")
        val after = cli.snapshot()
        assertEquals(RemoteState.RUNNING, after.devices[0].state)
        assertTrue(after.devices[0].serial.startsWith("emulator-"))
    }

    private suspend fun assertOutdated(block: suspend () -> Unit) {
        try {
            block()
            fail("expected Outdated")
        } catch (_: CliException.Outdated) {
        }
    }

    /** Runs the fake CLI with extra environment by wrapping it in a script. */
    private fun cliWithEnv(fake: Path, env: Map<String, String>): DroidPierCli {
        val exports = env.entries.joinToString("\n") { (k, v) -> "export $k='$v'" }
        return DroidPierCli(script("$exports\nexec '$fake' \"$@\""))
    }
}
