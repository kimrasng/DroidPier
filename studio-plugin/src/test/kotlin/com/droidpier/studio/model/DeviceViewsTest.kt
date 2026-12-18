package com.droidpier.studio.model

import com.droidpier.studio.cli.DeviceKind
import com.droidpier.studio.cli.RemoteDevice
import com.droidpier.studio.cli.RemoteState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DeviceViewsTest {
    private fun avd(state: RemoteState, connected: Boolean = false, message: String = "") =
        RemoteDevice("dev35", DeviceKind.AVD, state, connected, if (connected) "emulator-5584" else "", 35, message = message)

    private fun phone(connected: Boolean = false) =
        RemoteDevice("pixel7", DeviceKind.PHONE, RemoteState.UNKNOWN, connected, "192.168.0.23:5555")

    @Test
    fun titleNamesTheDevice() {
        assertEquals("dev35 · DroidPier", DeviceViews.compute(avd(RemoteState.STOPPED), true, null, null).title)
    }

    @Test
    fun stoppedAvdOffersStart() {
        val view = DeviceViews.compute(avd(RemoteState.STOPPED), true, null, null)
        assertEquals("중지됨", view.status)
        assertEquals(ActionView("시작", true), view.activation)
        assertEquals(ActionView("중지", false), view.deactivation)
        assertFalse(view.transitioning)
        assertNull(view.problem)
        assertEquals(listOf(Command.START, Command.CONNECT), DeviceViews.activationCommands(avd(RemoteState.STOPPED)))
    }

    @Test
    fun runningUnconnectedAvdOffersConnect() {
        val view = DeviceViews.compute(avd(RemoteState.RUNNING), true, null, null)
        assertEquals("실행 중 · 연결 안 됨", view.status)
        assertEquals(ActionView("연결", true), view.activation)
        assertEquals(ActionView("중지", true), view.deactivation)
        assertEquals(listOf(Command.CONNECT), DeviceViews.activationCommands(avd(RemoteState.RUNNING)))
    }

    @Test
    fun missingAgentIsAWarning() {
        val view = DeviceViews.compute(avd(RemoteState.RUNNING), false, null, null)
        assertEquals(Severity.WARNING, view.problem?.severity)
    }

    @Test
    fun onlineAdbDeviceIsReady() {
        val view = DeviceViews.compute(avd(RemoteState.RUNNING, connected = true), true, AdbState.ONLINE, null)
        assertEquals("실행 중 · 연결됨", view.status)
        assertTrue(view.ready)
        assertFalse(view.activation.enabled)
        assertEquals(ActionView("중지", true), view.deactivation)
    }

    @Test
    fun connectedByCliButNotYetInAdb() {
        val view = DeviceViews.compute(avd(RemoteState.RUNNING, connected = true), true, null, null)
        assertEquals("연결됨 · adb 확인 중", view.status)
        assertFalse("nothing to connect", view.activation.enabled)
        assertTrue(DeviceViews.activationCommands(avd(RemoteState.RUNNING, connected = true)).isEmpty())
    }

    @Test
    fun unauthorizedNeedsRekey() {
        val view = DeviceViews.compute(avd(RemoteState.RUNNING, connected = true), true, AdbState.UNAUTHORIZED, null)
        assertEquals("인증 필요", view.status)
        assertEquals(Severity.WARNING, view.problem?.severity)
        assertTrue(view.problem!!.message.contains("키 교체"))
        assertFalse(view.ready)
    }

    @Test
    fun transitionsDisableActions() {
        for (state in listOf(RemoteState.STARTING, RemoteState.STOPPING)) {
            val view = DeviceViews.compute(avd(state), true, null, null)
            assertTrue(view.transitioning)
            assertFalse(view.activation.enabled)
            assertFalse(view.deactivation.enabled)
        }
        val pending = DeviceViews.compute(avd(RemoteState.STOPPED), true, null, PendingOp.STARTING)
        assertEquals("시작 중…", pending.status)
        assertTrue(pending.transitioning)
        assertFalse(pending.activation.enabled)
    }

    @Test
    fun serverErrorIsShown() {
        val view = DeviceViews.compute(avd(RemoteState.ERROR, message = "KVM 없음"), true, null, null)
        assertEquals("오류", view.status)
        assertEquals(Problem(Severity.ERROR, "KVM 없음"), view.problem)
        assertEquals(ActionView("시작", true), view.activation)
    }

    @Test
    fun phoneConnectsAndDisconnects() {
        val idle = DeviceViews.compute(phone(), true, null, null)
        assertEquals("연결 안 됨", idle.status)
        assertEquals(ActionView("연결", true), idle.activation)
        assertEquals(ActionView("연결 해제", false), idle.deactivation)
        assertEquals(Command.DISCONNECT, DeviceViews.deactivationCommand(phone()))

        val online = DeviceViews.compute(phone(connected = true), true, AdbState.ONLINE, null)
        assertEquals("연결됨", online.status)
        assertEquals(ActionView("연결 해제", true), online.deactivation)
        assertEquals(Command.STOP, DeviceViews.deactivationCommand(avd(RemoteState.RUNNING)))
    }

    @Test
    fun cliMessageIsInformational() {
        val view = DeviceViews.compute(avd(RemoteState.STOPPED, message = "스냅샷 저장됨"), true, null, null)
        assertEquals(Problem(Severity.INFO, "스냅샷 저장됨"), view.problem)
    }
}
