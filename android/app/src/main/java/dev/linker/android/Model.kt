package dev.linker.android

import org.json.JSONArray
import org.json.JSONObject

// The parts of the daemon's API (internal/api, docs/api.md) the app shows.
// Parsed by hand with org.json: a few fields, no extra library.

data class Group(
    val name: String,
    val type: String,
    val members: List<String>,
    val selected: String,
    val now: String?,
)

data class Status(
    val version: String = "",
    val running: Boolean,
    val mode: String, // rule | global | direct
    val nodes: Int,
    val groups: List<Group>,
    val nicknames: Map<String, String>,
    val lastError: String?,
) {
    /** The group a beginner's "line" choice controls: the first select group. */
    val mainGroup: Group? get() = groups.firstOrNull { it.type == "select" }

    /** The main group's automatic member ("pick the fastest"), if any. */
    val autoMember: String?
        get() = mainGroup?.members?.firstOrNull { m -> groups.any { it.name == m && it.type == "url-test" } }

    private fun group(name: String) = groups.firstOrNull { it.name == name }

    /** The node traffic leaves from, following nested groups. */
    val exitNode: String?
        get() {
            val g = mainGroup ?: return null
            g.now?.takeIf { it.isNotEmpty() }?.let { return it }
            var cur = g.selected
            repeat(8) {
                val x = group(cur) ?: return cur.ifEmpty { null }
                cur = x.now?.takeIf { it.isNotEmpty() } ?: x.selected
            }
            return cur.ifEmpty { null }
        }

    /** What people see for a node: its nickname, else its name. */
    fun label(node: String) = nicknames[node] ?: node

    companion object {
        fun parse(o: JSONObject) = Status(
            version = o.optString("version"),
            running = o.optBoolean("running"),
            mode = o.optString("mode", "rule"),
            nodes = o.optInt("nodes"),
            groups = o.optJSONArray("groups").objects().map {
                Group(
                    name = it.optString("name"),
                    type = it.optString("type"),
                    members = it.optJSONArray("members").strings(),
                    selected = it.optString("selected"),
                    now = it.optString("now").ifEmpty { null },
                )
            },
            nicknames = o.optJSONObject("nicknames")?.let { n -> n.keys().asSequence().associateWith { n.optString(it) } } ?: emptyMap(),
            lastError = o.optString("last_error").ifEmpty { null },
        )
    }
}

data class Traffic(val upBps: Long, val downBps: Long) {
    companion object {
        fun parse(o: JSONObject) = Traffic(o.optLong("up_bps"), o.optLong("down_bps"))
    }
}

/** A latency test result: ms, or an error. */
data class Delay(val ms: Int?, val error: String?)

fun parseDelays(o: JSONObject): Map<String, Delay> {
    val d = o.optJSONObject("delays") ?: return emptyMap()
    return d.keys().asSequence().associateWith { k ->
        val x = d.getJSONObject(k)
        Delay(if (x.has("ms")) x.optInt("ms") else null, x.optString("error").ifEmpty { null })
    }
}

/** Latency quality, with the desktop's thresholds (web/src/region.ts). */
enum class Quality { Great, Ok, Slow, Down, Unknown }

fun qualityOf(d: Delay?): Quality = when {
    d == null -> Quality.Unknown
    d.error != null -> Quality.Down
    d.ms == null -> Quality.Unknown
    d.ms < 200 -> Quality.Great
    d.ms < 500 -> Quality.Ok
    else -> Quality.Slow
}

internal fun JSONArray?.strings(): List<String> =
    if (this == null) emptyList() else List(length()) { optString(it) }

internal fun JSONArray?.objects(): List<JSONObject> =
    if (this == null) emptyList() else List(length()) { optJSONObject(it) }.filterNotNull()

/** A node's measured exit (GET /v1/regions). */
data class Exit(val country: String?, val city: String?)

fun parseRegions(o: JSONObject): Map<String, Exit> =
    o.keys().asSequence().associateWith { k ->
        val x = o.getJSONObject(k)
        Exit(x.optString("country").ifEmpty { null }, x.optString("city").ifEmpty { null })
    }

/** Where each node comes from (GET /v1/nodes): "profile" or "subscription:<name>". */
fun parseSources(o: JSONObject): Map<String, String> =
    o.optJSONArray("nodes").objects().associate { it.optString("name") to it.optString("source", "profile") }

/** One entry of the request history (GET /v1/requests). */
data class Request(
    val id: String,
    val host: String,
    val destIp: String?,
    val destPort: String?,
    val network: String,
    val process: String?,
    val app: String?,
    val rule: String,
    val chain: List<String>,
    val via: String?, // direct | proxy | reject
    val upload: Long,
    val download: Long,
    val start: String,
    val end: String?,
    val active: Boolean,
    val error: String?,
    val errorCode: String?,
) {
    /** host:port, as people read an address. */
    val target: String get() = if (destPort.isNullOrEmpty()) host else "$host:$destPort"

    /** The line it went out on: the end of the chain, or null when direct. */
    val line: String? get() = chain.lastOrNull()?.takeIf { it != "DIRECT" && via != "direct" }

    /** The Android package it came from, when Linker knows it. */
    val pkg: String? get() = listOfNotNull(process, app).firstOrNull { it.contains('.') && !it.contains('/') }
}

fun parseRequests(o: JSONObject): List<Request> = o.optJSONArray("requests").objects().map {
    Request(
        id = it.optString("id"),
        host = it.optString("host").ifEmpty { it.optString("dest_ip") },
        destIp = it.optString("dest_ip").ifEmpty { null },
        destPort = it.optString("dest_port").ifEmpty { null },
        network = it.optString("network"),
        process = it.optString("process").ifEmpty { null },
        app = it.optString("app").ifEmpty { null },
        rule = it.optString("rule"),
        chain = it.optJSONArray("chain").strings(),
        via = it.optString("via").ifEmpty { null },
        upload = it.optLong("upload"),
        download = it.optLong("download"),
        start = it.optString("start"),
        end = it.optString("end").ifEmpty { null },
        active = it.optBoolean("active"),
        error = it.optString("error").ifEmpty { null },
        errorCode = it.optString("error_code").ifEmpty { null },
    )
}

/** A subscription (GET /v1/subscriptions); the URL comes masked. */
data class Subscription(
    val name: String,
    val nodes: Int,
    val updatedAt: String?,
    val lastError: String?,
    val failures: Int,
)

fun parseSubscriptions(a: JSONArray): List<Subscription> = a.objects().map {
    Subscription(
        name = it.optString("name"),
        nodes = it.optInt("nodes"),
        updatedAt = it.optString("updated_at").ifEmpty { null },
        lastError = it.optString("last_error").ifEmpty { null },
        failures = it.optInt("failures"),
    )
}

/** What "Paste links" holds: a subscription address rather than lines. */
fun looksLikeSubscription(text: String): Boolean {
    val t = text.trim()
    return !t.contains('\n') && (t.startsWith("https://") || t.startsWith("http://"))
}

/** The per-app VPN (the profile's android section): off, include or exclude, and the apps. */
data class PerApp(val mode: String, val apps: List<String>) {
    companion object {
        val Off = PerApp("off", emptyList())

        /** From GET /v1/settings, whose "android" is absent when not set. */
        fun fromSettings(o: JSONObject): PerApp {
            val a = o.optJSONObject("android") ?: return Off
            return PerApp(a.optString("per_app").ifEmpty { "off" }, a.optJSONArray("apps").strings())
        }
    }
}
