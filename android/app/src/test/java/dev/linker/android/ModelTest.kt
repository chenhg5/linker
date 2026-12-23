package dev.linker.android

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ModelTest {
    private fun status(json: String) = Status.parse(JSONObject(json))

    private val groups = """
        "groups": [
          {"name": "Proxy", "type": "select", "members": ["Auto", "HK", "JP", "DIRECT"], "selected": "Auto"},
          {"name": "Auto", "type": "url-test", "members": ["HK", "JP"], "selected": "JP", "now": "JP"}
        ]
    """

    @Test
    fun followsNestedGroupsToTheExit() {
        val s = status("""{"running": true, "mode": "rule", "nodes": 2, $groups, "nicknames": {"JP": "Tokyo"}}""")
        assertEquals("Proxy", s.mainGroup?.name)
        assertEquals("Auto", s.autoMember)
        assertEquals("JP", s.exitNode)
        assertEquals("Tokyo", s.label("JP"))
        assertEquals("HK", s.label("HK"))
    }

    @Test
    fun aNodeChosenByHandIsTheExit() {
        val s = status("""{"running": false, "mode": "global", "nodes": 2, "groups": [{"name": "Proxy", "type": "select", "members": ["HK"], "selected": "HK"}]}""")
        assertEquals("HK", s.exitNode)
        assertNull(s.autoMember)
        assertEquals("global", s.mode)
    }

    @Test
    fun offersAnAutomaticGroupOnlyWhereThereIsNone() {
        fun main(members: String, more: String = "") =
            status("""{"running": true, "mode": "rule", "nodes": 2, "groups": [{"name": "Proxy", "type": "select", "members": [$members], "selected": "HK"}$more]}""")
        assertEquals(true, main(""""HK", "JP", "DIRECT"""").canAddAuto)
        // One line is nothing to pick from; DIRECT and groups are no lines.
        val media = """, {"name": "Media", "type": "select", "members": ["HK"], "selected": "HK"}"""
        assertEquals(false, main(""""HK", "DIRECT", "Media"""", media).canAddAuto)
        // A smart group is automatic too: Linker would refuse a second one.
        val smart = main(""""HK", "JP", "Best"""", """, {"name": "Best", "type": "smart", "members": ["HK", "JP"], "selected": "HK"}""")
        assertEquals("Best", smart.autoMember)
        assertEquals(false, smart.canAddAuto)
        assertEquals(false, status("""{"running": false, "mode": "rule", "nodes": 0}""").canAddAuto)
    }

    @Test
    fun noGroupsNoLine() {
        val s = status("""{"running": false, "mode": "rule", "nodes": 0}""")
        assertNull(s.mainGroup)
        assertNull(s.exitNode)
    }

    @Test
    fun latencyQualityUsesTheDesktopThresholds() {
        assertEquals(Quality.Great, qualityOf(Delay(199, null)))
        assertEquals(Quality.Ok, qualityOf(Delay(200, null)))
        assertEquals(Quality.Slow, qualityOf(Delay(500, null)))
        assertEquals(Quality.Down, qualityOf(Delay(null, "timeout")))
        assertEquals(Quality.Unknown, qualityOf(null))
        val d = parseDelays(JSONObject("""{"delays": {"HK": {"ms": 64, "at": "x"}, "JP": {"error": "timeout", "at": "x"}}}"""))
        assertEquals(Delay(64, null), d["HK"])
        assertEquals(Delay(null, "timeout"), d["JP"])
    }

    @Test
    fun speeds() {
        assertEquals("820 B/s", dev.linker.android.ui.rate(820))
        assertEquals("1.4 MB/s", dev.linker.android.ui.rate(1_400_000))
    }
}
