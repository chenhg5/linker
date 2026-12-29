package dev.linker.android

import org.json.JSONObject

/** A network policy (docs/profile.md, network policies): on a network it matches, another mode or line. */
data class NetPolicy(
    val name: String,
    val routers: List<String> = emptyList(),
    val gateways: List<String> = emptyList(),
    val ranges: List<String> = emptyList(),
    val wifiNames: List<String> = emptyList(),
    val types: List<String> = emptyList(),
    val mode: String? = null,
    val select: Map<String, String> = emptyMap(),
    val hosts: Int = 0,
)

/** The network the phone is on, and the policies (GET /v1/network). */
data class NetPolicies(
    val known: Boolean,
    val online: Boolean = false,
    /** wifi, ethernet or other (mobile data). */
    val type: String = "",
    /** The local range the phone's address is in; null on mobile data. */
    val range: String? = null,
    /** The policy that applies here. */
    val active: String? = null,
    val policies: List<NetPolicy> = emptyList(),
) {
    companion object {
        fun parse(o: JSONObject): NetPolicies {
            val n = o.optJSONObject("network") ?: JSONObject()
            val type = n.optString("type")
            return NetPolicies(
                known = o.optBoolean("known"),
                online = n.optString("interface").isNotEmpty(),
                type = type,
                // A mobile network gives out another address all the time.
                range = if (type == "wifi" || type == "ethernet") localRange(n.optJSONArray("addrs").strings()) else null,
                active = o.optString("policy").ifEmpty { null },
                policies = o.optJSONArray("policies").objects().map { p ->
                    val m = p.optJSONObject("match") ?: JSONObject()
                    val sel = p.optJSONObject("select") ?: JSONObject()
                    NetPolicy(
                        name = p.optString("name"),
                        routers = m.optJSONArray("router").strings(),
                        gateways = m.optJSONArray("gateway").strings(),
                        ranges = m.optJSONArray("cidr").strings(),
                        wifiNames = m.optJSONArray("ssid").strings(),
                        types = m.optJSONArray("type").strings(),
                        mode = p.optString("mode").ifEmpty { null },
                        select = sel.keys().asSequence().associateWith { sel.optString(it) },
                        hosts = p.optJSONObject("hosts")?.length() ?: 0,
                    )
                },
            )
        }
    }
}

/** An IPv4 range: its first address and how many bits it fixes. */
private data class Range4(val first: Long, val bits: Int) {
    override fun toString() = listOf(24, 16, 8, 0).joinToString(".") { ((first shr it) and 255).toString() } + "/$bits"

    /** Either range holds the other. */
    fun overlaps(o: Range4): Boolean = mask(minOf(bits, o.bits)).let { first and it == o.first and it }
}

private fun mask(bits: Int): Long = (0xFFFFFFFFL shl (32 - bits)) and 0xFFFFFFFFL

private fun range4(s: String): Range4? {
    val parts = s.trim().split('/')
    if (parts.size > 2) return null
    val octets = parts[0].split('.')
    if (octets.size != 4 || octets.any { o -> o.isEmpty() || o.length > 3 || o.any { it !in '0'..'9' } || o.toInt() > 255 }) return null
    // One address without a length, as Linker reads it. Under /8 is no local network.
    val bits = if (parts.size == 2) parts[1].takeIf { b -> b.length in 1..2 && b.all { it in '0'..'9' } }?.toInt() ?: return null else 32
    if (bits !in 8..32) return null
    return Range4(octets.fold(0L) { a, o -> (a shl 8) or o.toLong() } and mask(bits), bits)
}

/** What was written as an IPv4 range ("192.168.1.0/24"), or null when it is none. */
fun addressRange(s: String): String? = range4(s)?.toString()

/** The range of the first IPv4 address with its length ("192.168.1.23/24" is in 192.168.1.0/24). */
fun localRange(addrs: List<String>): String? = addrs.firstNotNullOfOrNull { a -> range4(a)?.takeIf { it.bits < 32 }?.toString() }

/** What many routers hand out unless someone changes it. */
private val common = listOf("192.168.0.0/24", "192.168.1.0/24").mapNotNull(::range4)

/** Whether other networks likely use this range too. */
fun isCommonRange(s: String): Boolean = range4(s)?.let { r -> common.any { it.overlaps(r) } } == true
