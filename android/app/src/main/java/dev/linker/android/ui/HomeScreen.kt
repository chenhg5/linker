package dev.linker.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import dev.linker.android.Delay
import dev.linker.android.Quality
import dev.linker.android.R
import dev.linker.android.Status
import dev.linker.android.Traffic
import dev.linker.android.qualityOf

/**
 * Home: the Connect switch, the mode, the line in use and its latency, and
 * the speed. Desktop counterpart: web/src/pages/Home.tsx.
 */
@Composable
fun HomeScreen(
    status: Status?,
    traffic: Traffic?,
    delays: Map<String, Delay>,
    busy: Boolean,
    error: String?,
    onToggle: () -> Unit,
    onMode: (String) -> Unit,
    onChangeLine: () -> Unit,
) {
    val running = status?.running == true
    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text(stringResource(R.string.app_name), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)

        if (status != null && status.nodes == 0) Welcome()

        ConnectCard(status, running, busy, onToggle)

        ModeCard(status?.mode ?: "rule", enabled = status != null && !busy, onMode)

        LineCard(status, delays, onChangeLine)

        if (running && traffic != null) SpeedRow(traffic)

        error?.let { Text(stringResource(R.string.start_failed, it), color = MaterialTheme.colorScheme.error) }
    }
}

@Composable
private fun Welcome() {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer)) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.home_welcome), style = MaterialTheme.typography.titleMedium)
            Text(stringResource(R.string.home_welcome_body), style = MaterialTheme.typography.bodyMedium)
        }
    }
}

@Composable
private fun ConnectCard(status: Status?, running: Boolean, busy: Boolean, onToggle: () -> Unit) {
    val tones = LocalTones.current
    Column(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        val ring = if (running) tones.good else MaterialTheme.colorScheme.outlineVariant
        // One big round switch; its label is the action, as on the desktop.
        Surface(
            shape = CircleShape,
            color = if (running) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surfaceContainer,
            border = androidx.compose.foundation.BorderStroke(3.dp, ring),
            modifier = Modifier.size(150.dp).clip(CircleShape)
                .clickable(enabled = !busy && status != null, role = Role.Switch, onClick = onToggle),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Text(
                    stringResource(if (running) R.string.disconnect else R.string.connect),
                    style = MaterialTheme.typography.titleMedium,
                    color = if (running) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface,
                )
            }
        }
        Spacer(Modifier.size(14.dp))
        Text(
            stringResource(if (running) R.string.connected else R.string.not_connected),
            style = MaterialTheme.typography.headlineSmall,
        )
        Text(
            when {
                !running -> stringResource(R.string.tap_to_connect)
                status?.mode == "direct" -> stringResource(R.string.home_using_direct)
                else -> status?.exitNode?.let { stringResource(R.string.home_using, status.label(it)) }
                    ?: stringResource(R.string.home_using_unknown)
            },
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun ModeCard(mode: String, enabled: Boolean, onMode: (String) -> Unit) {
    val modes = listOf("rule" to R.string.mode_rule, "global" to R.string.mode_global, "direct" to R.string.mode_direct)
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
            modes.forEachIndexed { i, (m, label) ->
                SegmentedButton(
                    selected = mode == m,
                    onClick = { if (mode != m) onMode(m) },
                    enabled = enabled,
                    shape = SegmentedButtonDefaults.itemShape(i, modes.size),
                ) { Text(stringResource(label)) }
            }
        }
        Text(
            stringResource(
                when (mode) {
                    "global" -> R.string.mode_global_body
                    "direct" -> R.string.mode_direct_body
                    else -> R.string.mode_rule_body
                },
            ),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun LineCard(status: Status?, delays: Map<String, Delay>, onChangeLine: () -> Unit) {
    val group = status?.mainGroup
    val exit = status?.exitNode
    val auto = group != null && group.selected == status.autoMember
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(stringResource(R.string.home_line), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (exit == null || exit == "DIRECT") {
                    Text(stringResource(R.string.home_no_line), style = MaterialTheme.typography.titleMedium)
                    Text(stringResource(R.string.home_no_line_hint), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                } else {
                    val name = status.label(exit)
                    Text(
                        if (auto) stringResource(R.string.home_auto_place, name) else name,
                        style = MaterialTheme.typography.titleMedium,
                    )
                    Latency(delays[exit])
                }
            }
            if (group != null) TextButton(onClick = onChangeLine) { Text(stringResource(R.string.home_change)) }
        }
    }
}

/** A node's last latency: a coloured dot, the time and how good it is. */
@Composable
fun Latency(d: Delay?) {
    val q = qualityOf(d)
    if (q == Quality.Unknown) return
    val tones = LocalTones.current
    val color = when (q) {
        Quality.Great -> tones.good
        Quality.Ok -> tones.warn
        else -> tones.bad
    }
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Box(Modifier.size(8.dp).clip(CircleShape).background(color))
        val text = when (q) {
            Quality.Down -> stringResource(R.string.quality_down)
            else -> stringResource(R.string.latency_ms, d?.ms.toString()) + " · " + stringResource(
                when (q) {
                    Quality.Great -> R.string.quality_great
                    Quality.Ok -> R.string.quality_ok
                    else -> R.string.quality_slow
                },
            )
        }
        Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun SpeedRow(t: Traffic) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Speed(stringResource(R.string.upload), "↑ " + rate(t.upBps), Modifier.weight(1f))
        Speed(stringResource(R.string.download), "↓ " + rate(t.downBps), Modifier.weight(1f))
    }
}

@Composable
private fun Speed(label: String, value: String, modifier: Modifier) {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), modifier = modifier) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
            Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(value, style = MaterialTheme.typography.titleMedium)
        }
    }
}

/** Bytes per second as people read it: 820 B/s, 12.3 KB/s, 1.4 MB/s. */
fun rate(bps: Long): String = when {
    bps < 1000 -> "$bps B/s"
    bps < 1_000_000 -> "%.1f KB/s".format(bps / 1000.0)
    else -> "%.1f MB/s".format(bps / 1_000_000.0)
}

