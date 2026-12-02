package dev.linker.android.ui

import android.content.ClipboardManager
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import dev.linker.android.AppLabels
import dev.linker.android.AppState
import dev.linker.android.R
import dev.linker.android.Subscription
import dev.linker.android.looksLikeSubscription
import kotlinx.coroutines.launch
import java.time.Duration
import java.time.OffsetDateTime

private const val SOURCE_URL = "https://github.com/chenhg5/linker"

private sealed interface Dialog {
    data class AddSub(val url: String = "") : Dialog
    data object Paste : Dialog
    data class Remove(val name: String) : Dialog
}

/**
 * Settings: subscriptions (add, update, remove), adding lines from links,
 * and about. Desktop counterparts: Subscriptions.tsx and the import dialog.
 */
@Composable
fun SettingsScreen(state: AppState, labels: AppLabels) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var dialog by remember { mutableStateOf<Dialog?>(null) }
    val toast = { text: String -> Toast.makeText(context, text, Toast.LENGTH_SHORT).show() }
    // A read-only subpage: rules or modules.
    var page by rememberSaveable { mutableStateOf<String?>(null) }
    when (page) {
        "rules" -> return RulesScreen(state) { page = null }
        "modules" -> return ModulesScreen(state) { page = null }
    }

    LaunchedEffect(Unit) { state.refreshSubscriptions() }

    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text(stringResource(R.string.nav_settings), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)

        Section(stringResource(R.string.sub_title), stringResource(R.string.sub_subtitle)) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = { dialog = Dialog.AddSub() }, enabled = !state.busy) { Text(stringResource(R.string.add_subscription)) }
                OutlinedButton(onClick = { dialog = Dialog.Paste }, enabled = !state.busy) { Text(stringResource(R.string.paste_links)) }
            }
            val subs = state.subscriptions
            if (subs.isEmpty()) {
                Text(stringResource(R.string.sub_empty), style = MaterialTheme.typography.titleSmall)
                Text(stringResource(R.string.sub_empty_body), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else {
                subs.forEachIndexed { i, s ->
                    if (i > 0) HorizontalDivider()
                    SubscriptionRow(
                        s,
                        onUpdate = { scope.launch { state.run { updateSubscriptions(listOf(s.name)) } } },
                        onRemove = { dialog = Dialog.Remove(s.name) },
                    )
                }
                TextButton(onClick = { scope.launch { state.run { updateSubscriptions() } } }, enabled = !state.busy) {
                    Text(stringResource(R.string.sub_update_all))
                }
            }
        }

        Section(stringResource(R.string.per_app_title), null) { PerAppSection(state, labels) }

        // Rules and modules, read only: edited on the desktop.
        Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), modifier = Modifier.fillMaxWidth()) {
            NavRow(stringResource(R.string.rules_title)) { page = "rules" }
            HorizontalDivider()
            NavRow(stringResource(R.string.mod_title)) { page = "modules" }
        }

        Section(stringResource(R.string.auto_title), null) { AutoConnectSection(state) }

        Section(stringResource(R.string.about_title), null) {
            Text("Linker ${state.status?.version.orEmpty()}", style = MaterialTheme.typography.bodyLarge)
            Text(stringResource(R.string.about_license), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            TextButton(onClick = { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(SOURCE_URL))) }) {
                Text(stringResource(R.string.about_source))
            }
        }

        state.error?.let { Text(stringResource(R.string.start_failed, it), color = MaterialTheme.colorScheme.error) }
    }

    val addedMsg = stringResource(R.string.sub_added, "%s")
    when (val d = dialog) {
        is Dialog.AddSub -> AddSubscriptionDialog(d.url, onDismiss = { dialog = null }) { name, url ->
            dialog = null
            scope.launch { if (state.run { addSubscription(name, url) } != null) toast(addedMsg.replace("%s", name)) }
        }
        Dialog.Paste -> PasteDialog(
            onDismiss = { dialog = null },
            onAsSubscription = { url -> dialog = Dialog.AddSub(url) },
        ) { text ->
            dialog = null
            scope.launch {
                state.run { importNodes(text) }?.let { n ->
                    toast(context.resources.getQuantityString(R.plurals.imp_done, n, n))
                }
            }
        }
        is Dialog.Remove -> AlertDialog(
            onDismissRequest = { dialog = null },
            text = { Text(stringResource(R.string.sub_remove_confirm, d.name)) },
            confirmButton = {
                TextButton(onClick = { dialog = null; scope.launch { state.run { removeSubscription(d.name) } } }) {
                    Text(stringResource(R.string.sub_remove))
                }
            },
            dismissButton = { TextButton(onClick = { dialog = null }) { Text(stringResource(R.string.cancel)) } },
        )
        null -> {}
    }
}

/** A row that opens a subpage. */
@Composable
private fun NavRow(title: String, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 16.dp, vertical = 16.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
        Text("›", style = MaterialTheme.typography.titleLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun Section(title: String, subtitle: String?, content: @Composable () -> Unit) {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            subtitle?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            content()
        }
    }
}

/** "3 min ago" with the desktop's words, or "never". */
@Composable
private fun ago(iso: String?): String {
    val at = iso?.let { runCatching { OffsetDateTime.parse(it) }.getOrNull() } ?: return stringResource(R.string.sub_never)
    val m = Duration.between(at, OffsetDateTime.now()).toMinutes()
    return when {
        m < 1 -> stringResource(R.string.sub_just_now)
        m < 60 -> stringResource(R.string.sub_min, m.toString())
        m < 60 * 24 -> stringResource(R.string.sub_hour, (m / 60).toString())
        else -> stringResource(R.string.sub_day, (m / 60 / 24).toString())
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun SubscriptionRow(s: Subscription, onUpdate: () -> Unit, onRemove: () -> Unit) {
    val tones = LocalTones.current
    Row(
        Modifier.fillMaxWidth().combinedClickable(onClick = onUpdate, onLongClick = onRemove).padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(s.name, style = MaterialTheme.typography.bodyLarge)
            Text(pluralStringResource(R.plurals.sub_line, s.nodes, s.nodes, ago(s.updatedAt)), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            when {
                s.updatedAt == null && s.lastError != null -> Text(stringResource(R.string.sub_never_ok), style = MaterialTheme.typography.bodySmall, color = tones.bad)
                s.lastError != null -> Text(s.lastError, style = MaterialTheme.typography.bodySmall, color = tones.warn, maxLines = 2)
            }
        }
        TextButton(onClick = onRemove) { Text(stringResource(R.string.sub_remove)) }
    }
}

@Composable
private fun AddSubscriptionDialog(url0: String, onDismiss: () -> Unit, onAdd: (String, String) -> Unit) {
    var name by remember { mutableStateOf("") }
    var url by remember { mutableStateOf(url0) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.sub_add_title)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(name, { name = it }, label = { Text(stringResource(R.string.sub_name)) },
                    placeholder = { Text(stringResource(R.string.sub_name_placeholder)) }, singleLine = true)
                // The address is a secret: never logged, masked by the daemon afterwards.
                OutlinedTextField(url, { url = it }, label = { Text(stringResource(R.string.sub_url)) }, singleLine = true)
            }
        },
        confirmButton = {
            TextButton(onClick = { onAdd(name.trim(), url.trim()) }, enabled = name.isNotBlank() && looksLikeSubscription(url)) {
                Text(stringResource(R.string.sub_add_update))
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}

@Composable
private fun PasteDialog(onDismiss: () -> Unit, onAsSubscription: (String) -> Unit, onImport: (String) -> Unit) {
    val context = LocalContext.current
    var text by remember {
        // Start from the clipboard when it holds text, as people usually copy first.
        val clip = context.getSystemService(ClipboardManager::class.java)?.primaryClip
        mutableStateOf(clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(context)?.toString().orEmpty())
    }
    val isSub = looksLikeSubscription(text)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.imp_title)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.imp_body), style = MaterialTheme.typography.bodySmall)
                OutlinedTextField(text, { text = it }, modifier = Modifier.fillMaxWidth().heightIn(min = 120.dp))
                if (isSub) {
                    Text(stringResource(R.string.imp_looks_like_sub), style = MaterialTheme.typography.titleSmall)
                    Text(stringResource(R.string.imp_looks_like_sub_hint), style = MaterialTheme.typography.bodySmall)
                }
            }
        },
        confirmButton = {
            if (isSub) {
                TextButton(onClick = { onAsSubscription(text.trim()) }) { Text(stringResource(R.string.imp_add_as_sub)) }
            } else {
                TextButton(onClick = { onImport(text) }, enabled = text.isNotBlank()) { Text(stringResource(R.string.imp_import)) }
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}
