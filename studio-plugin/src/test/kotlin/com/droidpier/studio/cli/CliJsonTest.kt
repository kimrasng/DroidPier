package com.droidpier.studio.cli

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class CliJsonTest {
    @Test
    fun parsesContractSnapshot() {
        val snapshot = CliJson.parseSnapshot(
            """{"version":1,"server":"http://100.71.97.35:8080","user":"minji","agent":{"running":true},"devices":[
              {"name":"dev35","kind":"avd","state":"running","connected":true,"serial":"emulator-5584","api":35,"image":"google_apis_playstore","model":"","message":""},
              {"name":"pixel7","kind":"phone","state":"unknown","connected":false,"serial":"192.168.0.23:5555","api":0,"image":"","model":"Pixel 7","message":"페어링 필요"}]}""",
        )
        assertEquals(1, snapshot.version)
        assertEquals("http://100.71.97.35:8080", snapshot.server)
        assertEquals("minji", snapshot.user)
        assertTrue(snapshot.agentRunning)
        assertEquals(
            RemoteDevice("dev35", DeviceKind.AVD, RemoteState.RUNNING, true, "emulator-5584", 35, "google_apis_playstore", "", ""),
            snapshot.devices[0],
        )
        val phone = snapshot.devices[1]
        assertEquals(DeviceKind.PHONE, phone.kind)
        assertEquals(RemoteState.UNKNOWN, phone.state)
        assertFalse(phone.connected)
        assertNull("api 0 means unknown", phone.api)
        assertEquals("Pixel 7", phone.model)
        assertEquals("페어링 필요", phone.message)
    }

    @Test
    fun toleratesUnknownAndMissingFields() {
        val snapshot = CliJson.parseSnapshot(
            """{"version":2,"future":{"x":1},"devices":[{"name":"a","kind":"tablet","state":"hibernating","extra":[1,2]},{"kind":"avd"},{"name":"b","api":null,"serial":null}]}""",
        )
        assertEquals(2, snapshot.version)
        assertEquals("", snapshot.server)
        assertFalse("missing agent means not running", snapshot.agentRunning)
        assertEquals(listOf("a", "b"), snapshot.devices.map { it.name })
        assertEquals(DeviceKind.UNKNOWN, snapshot.devices[0].kind)
        assertEquals(RemoteState.UNKNOWN, snapshot.devices[0].state)
        assertEquals("", snapshot.devices[1].serial)
        assertNull(snapshot.devices[1].api)
    }

    @Test
    fun parsesAllStates() {
        val states = listOf("running", "stopped", "starting", "stopping", "error", "unknown", "RUNNING")
        val json = states.joinToString(",", """{"version":1,"devices":[""", "]}") { """{"name":"$it","state":"$it"}""" }
        assertEquals(
            listOf(
                RemoteState.RUNNING, RemoteState.STOPPED, RemoteState.STARTING, RemoteState.STOPPING,
                RemoteState.ERROR, RemoteState.UNKNOWN, RemoteState.RUNNING,
            ),
            CliJson.parseSnapshot(json).devices.map { it.state },
        )
    }

    @Test
    fun rejectsNonContractOutput() {
        assertThrows(CliFormatException::class.java) { CliJson.parseSnapshot("NAME  STATE\ndev35 running") }
        assertThrows(CliFormatException::class.java) { CliJson.parseSnapshot("""{"devices":[]}""") }
        assertThrows(CliFormatException::class.java) { CliJson.parseSnapshot("""{"version":1}""") }
        assertThrows(CliFormatException::class.java) { CliJson.parseSnapshot("""{"version":1,"devices":{}}""") }
        assertThrows(CliFormatException::class.java) { CliJson.parseSnapshot("""{"error":"x","code":"offline"}""") }
        assertThrows(CliFormatException::class.java) { CliJson.parseSnapshot("""{"version":1,"devices":[""") }
    }

    @Test
    fun parsesErrors() {
        assertEquals(
            CliError("이 노트북은 연결되어 있지 않습니다.", "not_linked"),
            CliJson.parseError("""{"error":"이 노트북은 연결되어 있지 않습니다.","code":"not_linked"}"""),
        )
        assertEquals(
            CliError("no such device", "not_found"),
            CliJson.parseError("warning: something\n{\"error\":\"no such device\",\"code\":\"not_found\"}\n"),
        )
        assertEquals(CliError("", "forbidden"), CliJson.parseError("""{"code":"forbidden"}"""))
        assertEquals(CliError("pretty", "offline"), CliJson.parseError("{\n  \"error\": \"pretty\",\n  \"code\": \"offline\"\n}"))
        assertNull(CliJson.parseError("Error: unknown command \"devices\""))
        assertNull(CliJson.parseError("""{"version":1,"devices":[]}"""))
    }
}
