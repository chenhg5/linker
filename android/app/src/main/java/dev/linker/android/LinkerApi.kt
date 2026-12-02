package dev.linker.android

import dev.linker.linkerkit.Manager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

/**
 * The daemon's HTTP API (docs/api.md), called in process through
 * Manager.call: no port, nothing other apps can reach. Phase 2 grows this
 * into a typed client for internal/api.
 */
class LinkerApi(private val manager: Manager) {
    private suspend fun call(method: String, path: String, body: String? = null): JSONObject =
        withContext(Dispatchers.IO) {
            val r = manager.call(method, path, body?.toByteArray())
            val json = if (r.body.isEmpty()) JSONObject() else JSONObject(String(r.body))
            if (r.status !in 200..299) {
                // Errors are {"code", "message", "suggestion", "retryable"}.
                throw ApiException(json.optString("message", "HTTP ${r.status}"), json.optString("code"))
            }
            json
        }

    suspend fun running(): Boolean = runCatching { call("GET", "/v1/status").optBoolean("running") }.getOrDefault(false)

    suspend fun start(): Result<JSONObject> = runCatching { call("POST", "/v1/core/start", "{}") }

    suspend fun stop(): Result<JSONObject> = runCatching { call("POST", "/v1/core/stop") }
}

class ApiException(message: String, val code: String) : Exception(message)
