package dev.linker.android

import android.app.Service
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Binder
import android.os.IBinder
import android.util.Log
import dev.linker.linkerkit.Manager
import org.json.JSONObject
import java.io.File

/**
 * Keeps the app's process going while the VPN is on and there are network
 * policies. The daemon, which follows the network and applies them, runs in
 * the app's process; off the screen, Android would pause or end it. The VPN
 * service (:vpn) binds this service, so the process lives as long as the
 * VPN; one Android ended starts again, with the daemon.
 *
 * Only with a policy: without one the app costs nothing in the background.
 * The file `hold-app` tells the VPN process (see [VpnState]).
 */
class AppHold : Service() {
    override fun onCreate() {
        super.onCreate()
        // Started for the VPN, with no screen: the daemon must run too.
        (application as LinkerApplication).manager.start()
    }

    override fun onBind(intent: Intent?): IBinder = Binder()

    /** The VPN service's side. */
    class Binding(private val context: Context) {
        private var connection: ServiceConnection? = null

        /** Binds or lets go, as the policies and the VPN say. */
        fun update(vpnOn: Boolean) {
            val want = vpnOn && file(context).exists()
            if (want == (connection != null)) return
            if (!want) {
                connection?.let { runCatching { context.unbindService(it) } }
                connection = null
                return
            }
            val c = object : ServiceConnection {
                override fun onServiceConnected(name: ComponentName?, service: IBinder?) {}
                override fun onServiceDisconnected(name: ComponentName?) {} // Android binds again by itself
            }
            val bound = runCatching { context.bindService(Intent(context, AppHold::class.java), c, Context.BIND_AUTO_CREATE) }
                .getOrDefault(false)
            if (bound) connection = c else {
                Log.w(TAG, "the app's process could not be bound")
                runCatching { context.unbindService(c) }
            }
        }
    }

    companion object {
        private const val TAG = "LinkerHold"

        private fun file(context: Context) = File(context.filesDir, "hold-app")

        /** After the daemon started or changed something: whether there are policies, told to a running VPN. */
        @Synchronized
        fun sync(context: Context, manager: Manager) {
            val r = runCatching { manager.call("GET", "/v1/network", null) }.getOrNull() ?: return
            if (r.status.toInt() != 200) return
            val want = NetPolicies.parse(JSONObject(String(r.body))).policies.isNotEmpty()
            val f = file(context)
            if (want == f.exists()) return
            runCatching { if (want) f.createNewFile() else f.delete() }
            // Not while the VPN is off: it reads the file when it starts.
            if (WidgetState.read(context).running) {
                runCatching {
                    context.startService(Intent(context, LinkerVpnService::class.java).setAction(LinkerVpnService.ACTION_STATE))
                }
            }
        }
    }
}
