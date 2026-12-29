package dev.linker.android

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NetPoliciesTest {
    @Test
    fun rangesAreWrittenAsLinkerReadsThem() {
        assertEquals("192.168.1.0/24", addressRange(" 192.168.1.23/24 "))
        assertEquals("10.20.0.0/16", addressRange("10.20.0.0/16"))
        assertEquals("172.16.128.0/17", addressRange("172.16.200.9/17"))
        assertEquals("192.168.1.5/32", addressRange("192.168.1.5"))
        for (bad in listOf("", "192.168.1", "192.168.1.256/24", "192.168.1.0/33", "192.168.1.0/", "0.0.0.0/0", "192.168.1.0/24/1", "home", "1.2.3.-4/24", "٣.1.1.1/24", "fd00::/8")) {
            assertNull(bad, addressRange(bad))
        }
    }

    @Test
    fun thisNetworksRangeComesFromItsIPv4Address() {
        assertEquals("192.168.31.0/24", localRange(listOf("fd00::5/64", "192.168.31.77/24")))
        assertNull(localRange(listOf("2001:db8::1/64")))
        assertNull(localRange(emptyList()))
    }

    @Test
    fun commonRangesAreTold() {
        assertTrue(isCommonRange("192.168.0.0/24"))
        assertTrue(isCommonRange("192.168.1.0/24"))
        assertTrue(isCommonRange("192.168.1.128/25"))
        assertTrue(isCommonRange("192.168.0.0/16"))
        assertFalse(isCommonRange("192.168.31.0/24"))
        assertFalse(isCommonRange("10.20.0.0/16"))
        assertFalse(isCommonRange("home"))
    }

    @Test
    fun readsTheNetworkAndItsPolicies() {
        val n = NetPolicies.parse(JSONObject("""{"known":true,"policy":"Home","mode":"direct",
            "network":{"interface":"wlan0","type":"wifi","addrs":["192.168.31.7/24"],"gateway":"192.168.31.1"},
            "policies":[{"name":"Home","match":{"cidr":["192.168.31.0/24"]},"mode":"direct"},
              {"name":"Office","match":{"router":["a4:2b:b0:01:02:03"],"type":["ethernet"]},"select":{"Proxy":"HK 03"},"hosts":{"bi.example.com":["10.20.0.33"]}}]}"""))
        assertTrue(n.known && n.online)
        assertEquals("192.168.31.0/24", n.range)
        assertEquals("Home", n.active)
        assertEquals(NetPolicy("Home", ranges = listOf("192.168.31.0/24"), mode = "direct"), n.policies[0])
        assertEquals(NetPolicy("Office", routers = listOf("a4:2b:b0:01:02:03"), types = listOf("ethernet"), select = mapOf("Proxy" to "HK 03"), hosts = 1), n.policies[1])
    }

    @Test
    fun mobileDataHasNoRange() {
        val n = NetPolicies.parse(JSONObject("""{"known":true,"network":{"interface":"rmnet0","type":"other","addrs":["10.33.2.9/30"]},"policies":[]}"""))
        assertTrue(n.online)
        assertNull(n.range)
        assertNull(n.active)
        assertFalse(NetPolicies.parse(JSONObject("""{"known":false,"network":{},"policies":[]}""")).online)
    }
}
