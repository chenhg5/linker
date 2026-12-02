package dev.linker.android.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AssistChip
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.linker.android.Delay
import dev.linker.android.Exit
import dev.linker.android.R
import dev.linker.android.Status
import dev.linker.android.countryName
import dev.linker.android.linkerLang
import dev.linker.android.placeOf

/** One line in the list, with what the filters and sections need. */
data class LineRow(
    val name: String,
    val title: String,
    val place: String,
    val flag: String,
    val region: String, // country code, or "?" when unknown
    val regionLabel: String,
    val source: String, // "manual" or "sub:<name>"
    val sourceLabel: String,
    val text: String, // lowercased, for search
)

private const val MANUAL = "manual"
private const val UNKNOWN = "?"

/**
 * The lines of the main group, grouped by country, with search, region and
 * source filters and a speed sort. Desktop counterpart:
 * web/src/pages/Locations.tsx.
 */
fun lineRows(status: Status, regions: Map<String, Exit>, sources: Map<String, String>, lang: String, manualLabel: String): List<LineRow> {
    val group = status.mainGroup ?: return emptyList()
    val groupNames = status.groups.map { it.name }.toSet()
    return group.members
        .filter { it != status.autoMember && it != "DIRECT" && it != "REJECT" && it !in groupNames }
        .map { m ->
            val exit = regions[m]
            val p = placeOf(m, lang, exit?.country, exit?.city)
            val src = sources[m] ?: "profile"
            val sub = src.removePrefix("subscription:").takeIf { src.startsWith("subscription:") }
            val nick = status.nicknames[m]
            LineRow(
                name = m,
                title = nick ?: p.label,
                place = p.place,
                flag = p.flag,
                region = p.code.ifEmpty { UNKNOWN },
                regionLabel = if (p.code.isNotEmpty()) countryName(p.code, lang) else p.place,
                source = if (sub != null) "sub:$sub" else MANUAL,
                sourceLabel = sub ?: manualLabel,
                text = "$m ${nick ?: ""} ${p.place} ${p.label}".lowercase(),
            )
        }
}

@Composable
fun LinesScreen(
    status: Status?,
    delays: Map<String, Delay>,
    regions: Map<String, Exit>,
    sources: Map<String, String>,
    testing: Boolean,
    busy: Boolean,
    onSelect: (group: String, member: String) -> Unit,
    onTest: (List<String>) -> Unit,
    onOpenGroup: (String) -> Unit = {},
) {
    val lang = remember { linkerLang() }
    val manual = stringResource(R.string.lines_manual)
    var query by rememberSaveable { mutableStateOf("") }
    var region by rememberSaveable { mutableStateOf("all") }
    var source by rememberSaveable { mutableStateOf("all") }
    var bySpeed by rememberSaveable { mutableStateOf(false) }

    val group = status?.mainGroup
    val all = if (status != null) lineRows(status, regions, sources, lang, manual) else emptyList()
    val needle = query.trim().lowercase()
    val searched = if (needle.isEmpty()) all else all.filter { needle in it.text }
    // A remembered filter whose region or source is gone shows everything.
    val regionOn = region.takeIf { r -> r != "all" && all.any { it.region == r } } ?: "all"
    val sourceOn = source.takeIf { s -> s != "all" && all.any { it.source == s } } ?: "all"
    var rows = searched.filter { (regionOn == "all" || it.region == regionOn) && (sourceOn == "all" || it.source == sourceOn) }
    if (bySpeed) {
        fun speed(n: String) = delays[n]?.let { if (it.error != null) 1e9 else (it.ms ?: 1e8).toDouble() } ?: 1e8
        rows = rows.sortedBy { speed(it.name) }
    }
    val sections = rows.groupBy { it.region }.let { m ->
        if (bySpeed) m else m.entries.sortedWith(compareBy({ it.key == UNKNOWN }, { -it.value.size })).associate { it.key to it.value }
    }
    val regionOptions = all.groupBy { it.region }.entries
        .sortedWith(compareBy({ it.key == UNKNOWN }, { -it.value.size }))
        .map { Triple(it.key, it.value.first().regionLabel, it.value.size) }
    val sourceOptions = all.groupBy { it.source }.entries.map { Triple(it.key, it.value.first().sourceLabel, it.value.size) }

    // What traffic uses now, and how it got there.
    val exit = status?.exitNode?.takeIf { it != "DIRECT" && it != "REJECT" }
    val auto = status?.autoMember
    val tagFor = @Composable { name: String ->
        when {
            name != exit -> null
            group?.selected == name -> stringResource(R.string.lines_current)
            group?.selected == auto -> stringResource(R.string.lines_auto_using)
            else -> stringResource(R.string.lines_exit_now)
        }
    }

    LazyColumn(contentPadding = PaddingValues(bottom = 24.dp)) {
        item {
            Column(Modifier.padding(horizontal = 20.dp, vertical = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.nav_lines), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
                        Text(stringResource(R.string.lines_subtitle), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    OutlinedButton(onClick = { onTest(rows.map { it.name }) }, enabled = !testing && rows.isNotEmpty()) {
                        if (testing) CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                        else Text(stringResource(R.string.lines_test))
                    }
                }
                val focus = LocalFocusManager.current
                OutlinedTextField(
                    value = query, onValueChange = { query = it }, singleLine = true,
                    // Search filters as people type; the key closes the keyboard.
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { focus.clearFocus() }),
                    placeholder = { Text(stringResource(R.string.lines_search)) },
                    modifier = Modifier.fillMaxWidth(),
                )
                if (regionOptions.size > 1) Chips(regionOptions, regionOn) { region = it }
                if (sourceOptions.size > 1) Chips(sourceOptions, sourceOn) { source = it }
                SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                    listOf(false to R.string.lines_sort_default, true to R.string.lines_sort_speed).forEachIndexed { i, (speed, label) ->
                        SegmentedButton(
                            selected = bySpeed == speed, onClick = { bySpeed = speed },
                            shape = SegmentedButtonDefaults.itemShape(i, 2),
                        ) { Text(stringResource(label)) }
                    }
                }
            }
        }
        if (group != null && auto != null) {
            item {
                LineItem(
                    flag = "⚡",
                    title = stringResource(R.string.home_auto),
                    // The Auto group's own pick, whether or not it is in use.
                    subtitle = status.groups.firstOrNull { it.name == auto }?.let { it.now ?: it.selected.ifEmpty { null } }
                        ?.let { "${stringResource(R.string.lines_auto_using)} ${status.label(it)}" }
                        ?: stringResource(R.string.lines_auto_body),
                    delay = delays[auto],
                    tag = if (group.selected == auto) stringResource(R.string.lines_current) else null,
                    enabled = !busy,
                    onClick = { onSelect(group.name, auto) },
                )
                HorizontalDivider()
            }
        }
        if (rows.isEmpty() && all.isNotEmpty()) {
            item {
                Column(Modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(stringResource(R.string.lines_no_match))
                    TextButton(onClick = { query = ""; region = "all"; source = "all" }) { Text(stringResource(R.string.lines_clear)) }
                }
            }
        }
        sections.forEach { (code, list) ->
            if (!bySpeed && sections.size > 1) {
                item(key = "h:$code") {
                    val first = list.first()
                    Text(
                        "${first.flag} ${first.regionLabel} · ${list.size}",
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 20.dp, top = 16.dp, bottom = 4.dp),
                    )
                }
            }
            items(list, key = { it.name }) { r ->
                LineItem(
                    flag = r.flag,
                    title = r.title,
                    subtitle = if (sourceOptions.size > 1) "${r.place} · ${r.sourceLabel}" else r.place,
                    delay = delays[r.name],
                    tag = tagFor(r.name),
                    enabled = !busy && group != null,
                    onClick = { group?.let { onSelect(it.name, r.name) } },
                )
            }
        }
        // Advanced: every other policy group, as the desktop's Policies page.
        if (status != null) policyGroupItems(status, onOpenGroup)
    }
}

@Composable
private fun Chips(options: List<Triple<String, String, Int>>, on: String, pick: (String) -> Unit) {
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        item { FilterChip(selected = on == "all", onClick = { pick("all") }, label = { Text(stringResource(R.string.all)) }) }
        items(options, key = { it.first }) { (key, label, n) ->
            FilterChip(selected = on == key, onClick = { pick(key) }, label = { Text("$label $n") })
        }
    }
}

@Composable
private fun LineItem(flag: String, title: String, subtitle: String, delay: Delay?, tag: String?, enabled: Boolean, onClick: () -> Unit) {
    val current = tag != null
    Surface(
        color = if (current) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
        modifier = Modifier.fillMaxWidth().clickable(enabled = enabled, onClick = onClick),
    ) {
        Row(Modifier.padding(horizontal = 20.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(flag, style = MaterialTheme.typography.titleLarge)
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(title, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                    if (tag != null) AssistChip(onClick = onClick, label = { Text(tag, style = MaterialTheme.typography.labelSmall) }, modifier = Modifier.padding(0.dp))
                }
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            DelayText(delay)
        }
    }
}

/** A line's latency at the end of its row, in the desktop's colours. */
@Composable
internal fun DelayText(d: Delay?) {
    val tones = LocalTones.current
    when {
        d == null -> Text(stringResource(R.string.lines_not_tested), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        d.error != null -> Text(stringResource(R.string.quality_down), style = MaterialTheme.typography.bodySmall, color = tones.bad)
        d.ms != null -> Text(
            stringResource(R.string.latency_ms, d.ms.toString()),
            style = MaterialTheme.typography.bodyMedium,
            color = when { d.ms < 200 -> tones.good; d.ms < 500 -> tones.warn; else -> tones.bad },
        )
    }
}
