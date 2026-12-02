package dev.linker.android

import android.net.VpnService
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Phase 1 screen: one Connect switch. The v0.1 UI (Home, Lines, Requests,
 * Settings) replaces it in phase 2 (docs/android-plan.md §5).
 */
class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val api = LinkerApi((application as LinkerApplication).manager)
        setContent {
            MaterialTheme(colorScheme = if (isSystemInDarkTheme()) darkColorScheme() else lightColorScheme()) {
                Surface(Modifier.fillMaxSize()) { ConnectScreen(api) }
            }
        }
    }
}

@Composable
private fun ConnectScreen(api: LinkerApi) {
    val scope = rememberCoroutineScope()
    var running by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val denied = stringResource(R.string.vpn_permission_denied)

    fun connect() = scope.launch {
        busy = true
        error = api.start().exceptionOrNull()?.message
        running = api.running()
        busy = false
    }

    // The system's VPN dialog, shown the first time (VpnService.prepare).
    val consent = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        if (it.resultCode == android.app.Activity.RESULT_OK) connect() else error = denied
    }
    val context = androidx.compose.ui.platform.LocalContext.current

    // Android 13+ shows the VPN's notification (status, Disconnect) only
    // with this permission; the VPN works without it.
    val notifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    LaunchedEffect(Unit) {
        if (android.os.Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED
        ) {
            notifications.launch(android.Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    LaunchedEffect(Unit) {
        while (true) {
            if (!busy) running = api.running()
            delay(1000)
        }
    }

    Column(
        Modifier.fillMaxSize().padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            stringResource(if (running) R.string.connected else R.string.not_connected),
            style = MaterialTheme.typography.headlineMedium,
        )
        if (!running) Text(stringResource(R.string.tap_to_connect))
        Button(enabled = !busy, onClick = {
            error = null
            if (running) {
                scope.launch {
                    busy = true
                    error = api.stop().exceptionOrNull()?.message
                    running = api.running()
                    busy = false
                }
            } else {
                val ask = VpnService.prepare(context)
                if (ask != null) consent.launch(ask) else connect()
            }
        }) {
            Text(stringResource(if (running) R.string.disconnect else R.string.connect))
        }
        error?.let { Text(stringResource(R.string.start_failed, it), color = MaterialTheme.colorScheme.error) }
    }
}
