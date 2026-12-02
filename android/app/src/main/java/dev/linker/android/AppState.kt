package dev.linker.android

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.delay

/**
 * What the screens show, refreshed from the daemon while the app is visible
 * (the daemon pushes nothing; polling stops with the screen).
 */
class AppState(val api: LinkerApi) {
    var status by mutableStateOf<Status?>(null)
        private set
    var traffic by mutableStateOf<Traffic?>(null)
        private set
    var delays by mutableStateOf<Map<String, Delay>>(emptyMap())
        private set
    var busy by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)

    suspend fun refresh() {
        runCatching { api.status() }.onSuccess { status = it }
        if (status?.running == true) {
            runCatching { api.traffic() }.onSuccess { traffic = it }
        } else {
            traffic = null
        }
        runCatching { api.delays() }.onSuccess { delays = it }
    }

    /** Refreshes every second until cancelled (the screen went away). */
    suspend fun poll() {
        while (true) {
            if (!busy) refresh()
            delay(1000)
        }
    }

    /** Runs a change, shows its error, then refreshes. */
    suspend fun act(block: suspend LinkerApi.() -> Unit) {
        busy = true
        error = null
        runCatching { api.block() }.onFailure { error = it.message }
        refresh()
        busy = false
    }
}
