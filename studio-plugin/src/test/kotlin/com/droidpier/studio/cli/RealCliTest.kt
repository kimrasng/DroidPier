package com.droidpier.studio.cli

import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.fail
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

/**
 * Checks the plugin's parser against a real `remote-android` build. Opt in with
 * `DROIDPIER_REAL_CLI=/path/to/remote-android ./gradlew test`.
 */
class RealCliTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val real = System.getenv("DROIDPIER_REAL_CLI")?.let(::File)

    /** Runs the real CLI with an empty HOME, i.e. on a laptop that was never linked. */
    private fun unlinkedCli(): DroidPierCli {
        assumeTrue("DROIDPIER_REAL_CLI not set", real?.canExecute() == true)
        val home = temp.newFolder("home")
        val wrapper = temp.newFile("remote-android")
        wrapper.writeText("#!/bin/sh\nexport HOME='${home.path}' XDG_CONFIG_HOME='${home.path}/.config' APPDATA='${home.path}'\nexec '${real!!.path}' \"$@\"\n")
        wrapper.setExecutable(true)
        return DroidPierCli(wrapper.toPath())
    }

    @Test
    fun unlinkedLaptopIsNotLinked() = runBlocking {
        val cli = unlinkedCli()
        expectNotLinked { cli.snapshot() }
        expectNotLinked { withTimeout(10_000) { cli.watch().toList() } }
        expectNotLinked { cli.device("start", "dev35") }
    }

    @Test
    fun currentUserSnapshotParses() = runBlocking {
        assumeTrue("DROIDPIER_REAL_CLI not set", real?.canExecute() == true)
        try {
            val snapshot = DroidPierCli(real!!.toPath()).snapshot()
            assertEquals(CliJson.SUPPORTED_VERSION, snapshot.version)
        } catch (_: CliException.NotLinked) {
            // A laptop that was never linked is a valid outcome too.
        }
    }

    private suspend fun expectNotLinked(block: suspend () -> Unit) {
        try {
            block()
            fail("expected NotLinked")
        } catch (_: CliException.NotLinked) {
        }
    }
}
