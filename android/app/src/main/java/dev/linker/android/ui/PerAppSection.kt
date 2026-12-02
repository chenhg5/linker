package dev.linker.android.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Checkbox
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import dev.linker.android.AppLabels
import dev.linker.android.AppState
import dev.linker.android.PerApp
import dev.linker.android.R
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Per-app VPN: all apps, only the chosen ones, or all but them (the
 * profile's android section, PATCH /v1/settings). Android only.
 */
@Composable
fun PerAppSection(state: AppState, labels: AppLabels) {
    val scope = rememberCoroutineScope()
    var choosing by remember { mutableStateOf(false) }
    val p = state.perApp
    LaunchedEffect(Unit) { state.refreshPerApp() }

    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(stringResource(R.string.per_app_body), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        val modes = listOf("off" to R.string.per_app_all, "include" to R.string.per_app_include, "exclude" to R.string.per_app_exclude)
        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
            modes.forEachIndexed { i, (m, label) ->
                SegmentedButton(
                    selected = p.mode == m,
                    enabled = !state.busy,
                    onClick = {
                        if (p.mode == m) return@SegmentedButton
                        // "Only these" needs at least one app: choose them first.
                        if (m == "include" && p.apps.isEmpty()) {
                            choosing = true
                        } else {
                            scope.launch { state.run { setPerApp(p.copy(mode = m)) } }
                        }
                    },
                    shape = SegmentedButtonDefaults.itemShape(i, modes.size),
                    // No check mark: the selected segment is already filled, and
                    // three labels need the whole width on a phone.
                    icon = {},
                ) { Text(stringResource(label), maxLines = 1, overflow = TextOverflow.Ellipsis) }
            }
        }
        OutlinedButton(onClick = { choosing = true }, enabled = !state.busy) {
            Text(pluralStringResource(R.plurals.per_app_choose, p.apps.size, p.apps.size))
        }
    }

    if (choosing) {
        AppPicker(labels, p.apps.toSet(), onDismiss = { choosing = false }) { apps ->
            choosing = false
            // Choosing apps while on "All apps" means limiting the VPN to them.
            val mode = if (p.mode == "off" && apps.isNotEmpty()) "include" else p.mode
            val next = if (apps.isEmpty() && mode == "include") PerApp.Off else PerApp(mode, apps.sorted())
            scope.launch { state.run { setPerApp(next) } }
        }
    }
}

@Composable
private fun AppPicker(labels: AppLabels, chosen0: Set<String>, onDismiss: () -> Unit, onSave: (List<String>) -> Unit) {
    val context = LocalContext.current
    var apps by remember { mutableStateOf<List<Pair<String, String>>?>(null) }
    var chosen by remember { mutableStateOf(chosen0) }
    var query by remember { mutableStateOf("") }
    val focus = LocalFocusManager.current
    LaunchedEffect(Unit) { apps = withContext(Dispatchers.IO) { labels.launchable(context.packageName) } }

    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(Modifier.fillMaxSize()) {
            Column {
                Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) }
                    Text(stringResource(R.string.per_app_title), style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
                    TextButton(onClick = { onSave(chosen.toList()) }) { Text(stringResource(R.string.save)) }
                }
                OutlinedTextField(
                    value = query, onValueChange = { query = it }, singleLine = true,
                    placeholder = { Text(stringResource(R.string.per_app_search)) },
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { focus.clearFocus() }),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
                )
                val needle = query.trim().lowercase()
                // Chosen apps first, then the rest, each by name.
                val list = apps.orEmpty()
                    .filter { (pkg, label) -> needle.isEmpty() || needle in label.lowercase() || needle in pkg }
                    .sortedBy { it.first !in chosen }
                LazyColumn(Modifier.fillMaxSize()) {
                    items(list, key = { it.first }) { (pkg, label) ->
                        val on = pkg in chosen
                        Row(
                            Modifier.fillMaxWidth().clickable { chosen = if (on) chosen - pkg else chosen + pkg }
                                .padding(horizontal = 16.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            val px = with(LocalDensity.current) { 36.dp.roundToPx() }
                            val icon = remember(pkg) { labels.icon(pkg, px) }
                            if (icon != null) Image(icon, null, Modifier.size(36.dp).clip(RoundedCornerShape(8.dp)))
                            Column(Modifier.weight(1f)) {
                                Text(label, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Text(pkg, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            }
                            Checkbox(checked = on, onCheckedChange = { chosen = if (it) chosen + pkg else chosen - pkg })
                        }
                    }
                }
            }
        }
    }
}
