package dev.linker.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.linker.android.Delay
import dev.linker.android.Exit
import dev.linker.android.Quality
import dev.linker.android.R
import dev.linker.android.Status
import dev.linker.android.Traffic
import dev.linker.android.linkerLang
import dev.linker.android.placeOf
import dev.linker.android.qualityOf

/**
 * Home, as the desktop's (web/src/pages/Home.tsx) on a phone: the state
 * with its dot and the line in use, live speed, the Connect button; then
 * the line ("Change" opens Lines) and how Linker works (the mode).
 */
@Composable
fun HomeScreen(
    status: Status?,
    traffic: Traffic?,
    delays: Map<String, Delay>,
    regions: Map<String, Exit> = emptyMap(),
    busy: Boolean,
    error: String?,
    onToggle: () -> Unit,
    onMode: (String) -> Unit,
    onChangeLine: () -> Unit,
) {
    val running = status?.running == true
    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(horizontal = PageGutter).padding(top = 8.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Brand()

        if (status != null && status.nodes == 0) Welcome()

        ConnectionCard(status, traffic, delays, regions, running, busy, onToggle)

        LineCard(status, delays, regions, onChangeLine)

        ModeCard(status?.mode ?: "rule", enabled = status != null && !busy, onMode)

        error?.let { ErrorNote(stringResource(R.string.start_failed, it)) }
    }
}

/** The mark and the name, as the desktop's sidebar shows them. */
@Composable
private fun Brand() {
    val c = linkerColors
    Row(Modifier.padding(start = 4.dp, top = 8.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Box(Modifier.size(30.dp).background(c.fg, RoundedCornerShape(8.dp)), contentAlignment = Alignment.Center) {
            Icon(painterResource(R.drawable.ic_logo_mark), contentDescription = null, tint = c.bg, modifier = Modifier.size(16.dp))
        }
        Text(stringResource(R.string.app_name), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
    }
}

@Composable
private fun Welcome() {
    val c = linkerColors
    LinkerCard(Modifier.fillMaxWidth()) {
        Row(Modifier.padding(16.dp), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            IconBadge(R.drawable.lc_power)
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(stringResource(R.string.home_welcome), style = MaterialTheme.typography.titleMedium)
                Text(stringResource(R.string.home_welcome_body), style = MaterialTheme.typography.bodySmall, color = c.muted)
            }
        }
    }
}

@Composable
private fun ConnectionCard(
    status: Status?,
    traffic: Traffic?,
    delays: Map<String, Delay>,
    regions: Map<String, Exit>,
    running: Boolean,
    busy: Boolean,
    onToggle: () -> Unit,
) {
    val c = linkerColors
    val lang = remember { linkerLang() }
    val direct = status?.mode == "direct"
    val exit = status?.exitNode
    LinkerCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(start = 18.dp, end = 14.dp, top = 14.dp, bottom = 16.dp)) {
            // The desktop's status card: the state with its dot, and a small
            // button beside it, never a big switch (it took the screen and
            // was easy to tap by mistake). Its label is the action; on a
            // phone, connecting turns the VPN on or off.
            Row(verticalAlignment = Alignment.CenterVertically) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.weight(1f).semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite; heading() },
                ) {
                    StatusDot(
                        color = when {
                            running && direct -> c.warn
                            running -> c.good
                            else -> c.fg.copy(alpha = 0.25f)
                        },
                        pulse = running && !direct,
                    )
                    Text(
                        stringResource(if (running) R.string.connected else R.string.not_connected),
                        style = MaterialTheme.typography.headlineSmall.copy(fontSize = 22.sp, lineHeight = 28.sp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Spacer(Modifier.width(8.dp))
                if (running) {
                    GhostButton(stringResource(R.string.disconnect), onToggle, enabled = status != null, busy = busy, icon = R.drawable.lc_power)
                } else {
                    PrimaryButton(stringResource(R.string.connect), onToggle, enabled = status != null, busy = busy, icon = R.drawable.lc_power)
                }
            }
            Spacer(Modifier.height(2.dp))
            // What traffic uses now, and how good it is (the desktop's line
            // under the title), wrapping as one sentence.
            val using = when {
                !running -> stringResource(R.string.tap_to_connect)
                direct -> stringResource(R.string.home_using_direct)
                exit != null && exit != "DIRECT" -> {
                    val p = placeOf(exit, lang, regions[exit]?.country, regions[exit]?.city)
                    val name = status.nicknames[exit] ?: p.place.ifEmpty { exit }
                    val auto = status.mainGroup?.selected == status.autoMember
                    stringResource(R.string.home_using, if (auto) stringResource(R.string.home_auto_place, name) else name)
                }
                else -> stringResource(R.string.home_using_unknown)
            }
            val quality = if (running && !direct && exit != null && exit != "DIRECT") qualityText(delays[exit]) else null
            Text(
                buildAnnotatedString {
                    append(using)
                    quality?.let { (text, tone) ->
                        withStyle(SpanStyle(color = tone, fontWeight = FontWeight.Medium, fontFeatureSettings = "tnum")) { append(" · $text") }
                    }
                },
                style = MaterialTheme.typography.bodyMedium,
                color = c.muted,
            )
            Spacer(Modifier.height(14.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                Speed(R.drawable.lc_arrow_up, stringResource(R.string.upload), if (running && traffic != null) rate(traffic.upBps) else "—", Modifier.weight(1f))
                Speed(R.drawable.lc_arrow_down, stringResource(R.string.download), if (running && traffic != null) rate(traffic.downBps) else "—", Modifier.weight(1f))
            }
        }
    }
}

/** "Fast 120 ms" for the line in use, in its latency colour; null before it is tested. */
@Composable
private fun qualityText(d: Delay?): Pair<String, androidx.compose.ui.graphics.Color>? {
    val c = linkerColors
    val q = qualityOf(d)
    if (q == Quality.Unknown) return null
    val (word, tone) = when (q) {
        Quality.Great -> R.string.quality_great to c.good
        Quality.Ok -> R.string.quality_ok to c.warn
        Quality.Slow -> R.string.quality_slow to c.bad
        else -> R.string.quality_down to c.bad
    }
    val ms = d?.ms?.takeIf { q != Quality.Down }?.let { " " + stringResource(R.string.latency_ms, it.toString()) }.orEmpty()
    // One piece when the line wraps.
    return (stringResource(word) + ms).replace(' ', '\u00A0') to tone
}

@Composable
private fun Speed(icon: Int, label: String, value: String, modifier: Modifier) {
    val c = linkerColors
    Column(modifier.semantics(mergeDescendants = true) {}) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Icon(painterResource(icon), contentDescription = null, tint = c.muted, modifier = Modifier.size(13.dp))
            Text(label, style = MaterialTheme.typography.labelMedium, color = c.muted)
        }
        Text(value, style = MaterialTheme.typography.titleLarge.merge(Numeric).copy(fontSize = 19.sp, lineHeight = 24.sp), maxLines = 1)
    }
}

/** The line (the desktop's Location card): flag, place, the line's name; Change opens Lines. */
@Composable
private fun LineCard(status: Status?, delays: Map<String, Delay>, regions: Map<String, Exit>, onChangeLine: () -> Unit) {
    val c = linkerColors
    val lang = remember { linkerLang() }
    val group = status?.mainGroup
    val exit = status?.exitNode
    val auto = group != null && group.selected == status.autoMember
    LinkerCard(Modifier.fillMaxWidth(), onClick = if (group != null) onChangeLine else null) {
        Column(Modifier.padding(start = 16.dp, end = 8.dp, top = 8.dp, bottom = 16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.home_line), style = MaterialTheme.typography.labelLarge, color = c.muted, modifier = Modifier.weight(1f))
                if (group != null) LinkButton(stringResource(R.string.home_change), onChangeLine, chevron = true)
            }
            Spacer(Modifier.height(4.dp))
            if (exit == null || exit == "DIRECT") {
                Text(stringResource(R.string.home_no_line), style = MaterialTheme.typography.titleMedium)
                Text(stringResource(R.string.home_no_line_hint), style = MaterialTheme.typography.bodySmall, color = c.muted)
            } else {
                val p = placeOf(exit, lang, regions[exit]?.country, regions[exit]?.city)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.padding(end = 8.dp)) {
                    Flag(p.flag.ifEmpty { "🌐" }, 28.sp)
                    Column(Modifier.weight(1f)) {
                        Text(
                            if (auto) stringResource(R.string.home_auto) else p.place.ifEmpty { status.label(exit) },
                            style = MaterialTheme.typography.titleMedium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            status.nicknames[exit] ?: p.label,
                            style = MaterialTheme.typography.bodySmall,
                            color = c.muted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    SignalBars(delays[exit])
                    DelayText(delays[exit])
                }
            }
        }
    }
}

/** How Linker works (the desktop's mode card): rule, global, direct, and what the choice means. */
@Composable
private fun ModeCard(mode: String, enabled: Boolean, onMode: (String) -> Unit) {
    val c = linkerColors
    val modes = listOf(
        "rule" to stringResource(R.string.mode_rule),
        "global" to stringResource(R.string.mode_global),
        "direct" to stringResource(R.string.mode_direct),
    )
    LinkerCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text(stringResource(R.string.home_how), style = MaterialTheme.typography.labelLarge, color = c.muted)
            Segmented(modes, mode, onMode, enabled = enabled)
            Text(
                stringResource(
                    when (mode) {
                        "global" -> R.string.mode_global_body
                        "direct" -> R.string.mode_direct_body
                        else -> R.string.mode_rule_body
                    },
                ),
                style = MaterialTheme.typography.bodySmall,
                color = c.muted,
            )
        }
    }
}

/** Bytes per second as people read it: 820 B/s, 12.3 KB/s, 1.4 MB/s. */
fun rate(bps: Long): String = when {
    bps < 1000 -> "$bps B/s"
    bps < 1_000_000 -> "%.1f KB/s".format(bps / 1000.0)
    else -> "%.1f MB/s".format(bps / 1_000_000.0)
}
