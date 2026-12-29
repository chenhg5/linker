package dev.linker.android.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.linker.android.AppState
import dev.linker.android.Group
import dev.linker.android.NetPolicies
import dev.linker.android.NetPolicy
import dev.linker.android.R
import dev.linker.android.addressRange
import dev.linker.android.isCommonRange
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Switch by network (network_policies): another mode or line on networks in
 * an address range. The desktop's counterpart is NetworkPolicies.tsx; it
 * also matches by router, which Android does not let apps read, and by
 * Wi-Fi name, which would need the location permission.
 */
@Composable
fun NetPoliciesScreen(state: AppState, onBack: () -> Unit) {
    val scope = rememberCoroutineScope()
    var info by remember { mutableStateOf<NetPolicies?>(null) }
    var adding by rememberSaveable { mutableStateOf(false) }
    var removing by remember { mutableStateOf<String?>(null) }
    // The network can change while the page is open.
    LaunchedEffect(Unit) {
        while (true) {
            state.netPolicies()?.let { info = it }
            delay(3000)
        }
    }
    val now = info
    if (adding && now != null) {
        BackHandler { adding = false }
        return NetPolicyForm(now, state.status?.mainGroup, state.busy, { adding = false }) { name, range, mode, line ->
            scope.launch {
                val group = state.status?.mainGroup?.name
                if (state.run { addNetPolicy(name, range, mode, group, line) } != null) adding = false
                state.netPolicies()?.let { info = it }
            }
        }
    }
    BackHandler(onBack = onBack)
    NetPolicyList(now, state.busy, onBack, { adding = true }) { removing = it }
    removing?.let { name ->
        LinkerDialog(
            onDismiss = { removing = null },
            title = null,
            confirm = stringResource(R.string.sub_remove),
            onConfirm = {
                removing = null
                scope.launch {
                    state.run { removeNetPolicy(name) }
                    state.netPolicies()?.let { info = it }
                }
            },
            destructive = true,
        ) { Text(stringResource(R.string.np_remove, name), style = MaterialTheme.typography.bodyMedium) }
    }
}

/** The network now and the policies, in the order Linker tries them. */
@Composable
internal fun NetPolicyList(info: NetPolicies?, busy: Boolean, onBack: () -> Unit, onAdd: () -> Unit, onRemove: (String) -> Unit) {
    val c = linkerColors
    LazyColumn(contentPadding = PaddingValues(bottom = 24.dp)) {
        item { PageTitle(stringResource(R.string.np_title), onBack) }
        if (info == null) {
            item { Loading() }
            return@LazyColumn
        }
        item {
            LinkerCard(Modifier.fillMaxWidth().padding(horizontal = PageGutter, vertical = 8.dp)) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        when {
                            !info.known -> stringResource(R.string.np_reading)
                            !info.online -> stringResource(R.string.np_offline)
                            else -> stringResource(R.string.np_now, kind(info.type))
                        },
                        style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium,
                    )
                    info.range?.let { Text(it, style = MaterialTheme.typography.bodyMedium.merge(Numeric), color = c.muted) }
                    Text(
                        info.active?.let { stringResource(R.string.np_in_force, it) } ?: stringResource(R.string.np_hint),
                        style = MaterialTheme.typography.bodySmall, color = c.muted,
                    )
                }
            }
        }
        itemsIndexed(info.policies, key = { _, p -> p.name }) { i, p ->
            Column(Modifier.padding(horizontal = PageGutter).cardItem(i == 0, i == info.policies.lastIndex, c.panel, c.line)) {
                PolicyRow(p, p.name == info.active, busy) { onRemove(p.name) }
                if (i != info.policies.lastIndex) RowDivider()
            }
        }
        item {
            GhostButton(
                stringResource(R.string.np_add), onAdd,
                Modifier.fillMaxWidth().padding(horizontal = PageGutter, vertical = 12.dp),
                enabled = !busy && info.known, icon = R.drawable.lc_plus, large = true,
            )
        }
    }
}

@Composable
private fun PolicyRow(p: NetPolicy, active: Boolean, busy: Boolean, onRemove: () -> Unit) {
    val c = linkerColors
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, end = 4.dp, top = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(p.name, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                if (active) Tag(stringResource(R.string.np_active), c.good)
            }
            Text(conditions(p), style = MaterialTheme.typography.bodySmall, color = c.muted)
            Text(effects(p), style = MaterialTheme.typography.bodySmall, color = c.muted)
        }
        IconAction(stringResource(R.string.np_remove, p.name), R.drawable.lc_trash_2, !busy, onRemove) {
            Icon(painterResource(R.drawable.lc_trash_2), contentDescription = null, tint = c.muted, modifier = Modifier.size(20.dp))
        }
    }
}

/** Any one of these is enough; a computer can write some that never match on a phone. */
@Composable
private fun conditions(p: NetPolicy): String = (
    p.ranges.map { stringResource(R.string.np_cidr, it) } +
        p.wifiNames.map { stringResource(R.string.np_wifi_named, it) } +
        p.routers.map { stringResource(R.string.np_router, it) } +
        p.gateways.map { stringResource(R.string.np_gateway, it) } +
        p.types.map { kind(it) }
    ).joinToString(" · ")

@Composable
private fun effects(p: NetPolicy): String = (
    listOfNotNull(p.mode?.let { modeName(it) }) +
        p.select.map { (group, line) -> "$group → $line" } +
        listOfNotNull(p.hosts.takeIf { it > 0 }?.let { pluralStringResource(R.plurals.np_hosts_count, it, it) })
    ).joinToString(" · ")

@Composable
private fun kind(type: String): String = when (type) {
    "wifi" -> "Wi-Fi"
    "ethernet" -> stringResource(R.string.np_ethernet)
    else -> stringResource(R.string.np_other)
}

@Composable
private fun modeName(mode: String): String = when (mode) {
    "rule" -> stringResource(R.string.np_mode_rule)
    "global" -> stringResource(R.string.np_mode_global)
    "direct" -> stringResource(R.string.np_mode_direct)
    else -> mode
}

/** Adds a policy: the range (this network's, unless written otherwise), and what to use there. */
@Composable
internal fun NetPolicyForm(
    info: NetPolicies,
    group: Group?,
    busy: Boolean,
    onBack: () -> Unit,
    onSave: (name: String, range: String, mode: String?, line: String?) -> Unit,
) {
    var name by rememberSaveable { mutableStateOf("") }
    var written by rememberSaveable { mutableStateOf(info.range.orEmpty()) }
    var mode by rememberSaveable { mutableStateOf("direct") }
    var line by rememberSaveable { mutableStateOf("") }
    var picking by remember { mutableStateOf(false) }
    val c = linkerColors
    val keep = stringResource(R.string.np_keep)
    val taken = info.policies.any { it.name == name.trim() }
    val range = addressRange(written)
    val ok = name.isNotBlank() && !taken && range != null && (mode != "keep" || line.isNotEmpty())

    Column(Modifier.imePadding().verticalScroll(rememberScrollState()).padding(bottom = 24.dp)) {
        PageTitle(stringResource(R.string.np_add), onBack)
        Column(Modifier.padding(horizontal = PageGutter, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Text(stringResource(R.string.np_range_hint), style = MaterialTheme.typography.bodySmall, color = c.muted)
            LinkerTextField(
                name, { name = it.replace("\n", "") }, Modifier.fillMaxWidth(),
                label = stringResource(R.string.np_name), placeholder = stringResource(R.string.np_name_placeholder),
            )
            if (taken) ErrorNote(stringResource(R.string.np_name_taken))
            LinkerTextField(
                written, { written = it.replace("\n", "") }, Modifier.fillMaxWidth(),
                label = stringResource(R.string.np_range), placeholder = "10.20.0.0/16",
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.None, autoCorrectEnabled = false),
            )
            when {
                written.isBlank() -> if (info.range == null) Text(stringResource(R.string.np_range_none), style = MaterialTheme.typography.bodySmall, color = c.muted)
                range == null -> ErrorNote(stringResource(R.string.np_range_bad))
                isCommonRange(range) -> Text(stringResource(R.string.np_range_common), style = MaterialTheme.typography.bodySmall, color = LocalTones.current.warn)
            }
            SectionLabel(stringResource(R.string.np_mode_label))
            LinkerCard(Modifier.fillMaxWidth()) {
                listOf("direct", "rule", "global", "keep").forEachIndexed { i, m ->
                    if (i > 0) RowDivider()
                    ChoiceRow(if (m == "keep") keep else modeName(m), m == mode) { mode = m }
                }
            }
            // No line is used while everything goes direct.
            if (group != null && mode != "direct") PickField(group.name, line.ifEmpty { keep }) { picking = true }
            PrimaryButton(
                stringResource(R.string.np_save),
                { range?.let { onSave(name.trim(), it, mode.takeIf { m -> m != "keep" }, line.takeIf { l -> l.isNotEmpty() && mode != "direct" }) } },
                Modifier.fillMaxWidth(), enabled = ok, busy = busy, large = true,
            )
        }
    }
    if (picking && group != null) {
        PickSheet(group.name, listOf(keep) + group.members, line.ifEmpty { keep }, { picking = false }) {
            line = if (it == keep) "" else it
            picking = false
        }
    }
}
