package com.droidpier.studio.cli

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.nio.file.Path
import java.nio.file.Paths

class CliLocatorTest {
    @get:Rule
    val temp = TemporaryFolder()

    private fun locator(
        env: Map<String, String> = emptyMap(),
        home: String = "/home/minji",
        windows: Boolean = false,
        existing: Set<Path> = emptySet(),
    ) = CliLocator(env::get, home, windows) { it in existing }

    @Test
    fun prefersInstallerLocationOverPath() {
        val installed = Paths.get("/home/minji/.local/bin/remote-android")
        val onPath = Paths.get("/usr/bin/remote-android")
        val result = locator(env = mapOf("PATH" to "/usr/bin:/bin"), existing = setOf(installed, onPath)).locate()
        assertEquals(installed, result.path)
        assertFalse(result.fromOverride)
    }

    @Test
    fun searchesPathInOrder() {
        val second = Paths.get("/opt/b/remote-android")
        val result = locator(env = mapOf("PATH" to "/opt/a::/opt/b:~/bin"), existing = setOf(second)).locate()
        assertEquals(second, result.path)
        assertEquals(
            listOf(
                "/home/minji/.local/bin/remote-android", "/opt/a/remote-android", "/opt/b/remote-android",
                "/home/minji/bin/remote-android", "/opt/homebrew/bin/remote-android", "/usr/local/bin/remote-android",
            ).map { Paths.get(it) },
            result.tried,
        )
    }

    @Test
    fun reportsEveryLocationWhenMissing() {
        val result = locator(env = mapOf("PATH" to "/usr/bin")).locate()
        assertNull(result.path)
        assertTrue(Paths.get("/home/minji/.local/bin/remote-android") in result.tried)
        assertTrue(Paths.get("/usr/bin/remote-android") in result.tried)
    }

    @Test
    fun settingOverridesEverything() {
        val custom = Paths.get("/home/minji/tools/remote-android")
        val installed = Paths.get("/home/minji/.local/bin/remote-android")
        val loc = locator(env = mapOf("DROIDPIER_CLI" to "/elsewhere"), existing = setOf(custom, installed))
        val result = loc.locate("~/tools/remote-android")
        assertEquals(custom, result.path)
        assertTrue(result.fromOverride)

        val missing = loc.locate("/does/not/exist")
        assertNull("a wrong override is not silently replaced", missing.path)
        assertEquals(listOf(Paths.get("/does/not/exist")), missing.tried)
    }

    @Test
    fun environmentOverrideAppliesWithoutSetting() {
        val fake = Paths.get("/work/fake-remote-android")
        val result = locator(env = mapOf("DROIDPIER_CLI" to fake.toString()), existing = setOf(fake)).locate("  ")
        assertEquals(fake, result.path)
        assertTrue(result.fromOverride)
    }

    @Test
    fun windowsUsesLocalAppDataAndExe() {
        // Paths are built with the host separator; only the components matter here.
        val local = temp.newFolder("Local").toString()
        val expected = Paths.get(local, "Programs", "remote-android", "remote-android.exe")
        val result = locator(
            env = mapOf("LOCALAPPDATA" to local, "PATH" to ""),
            home = temp.root.toString(),
            windows = true,
            existing = setOf(expected),
        ).locate()
        assertEquals(expected, result.path)
        assertEquals(expected, result.tried.first())
        assertEquals(Paths.get(temp.root.toString(), ".local", "bin", "remote-android.exe"), result.tried[1])
    }

    @Test
    fun realFilesystemRequiresExecutable() {
        val dir = temp.newFolder("bin")
        val file = dir.resolve("remote-android")
        file.writeText("#!/bin/sh\n")
        val loc = CliLocator(mapOf("PATH" to dir.toString())::get, temp.root.toString(), false)
        file.setExecutable(false)
        assertNull(loc.locate().path)
        file.setExecutable(true)
        assertEquals(file.toPath(), loc.locate().path)
    }
}
