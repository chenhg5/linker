package dev.linker.probe

import android.Manifest
import android.app.Activity
import android.app.Application
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.ClipData
import android.content.ClipboardManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.location.LocationManager
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.VpnService
import android.net.wifi.WifiInfo
import android.net.wifi.WifiManager
import android.os.Binder
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.system.OsConstants
import android.util.Log
import android.widget.Button
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import java.time.LocalTime
import java.time.temporal.ChronoUnit

private const val TICK = 10_000L

/**
 * Reads the Wi-Fi name in the app's process, as Linker's daemon would, every
 * 10 seconds and whenever the network changes. It notes only whether a name
 * came, never the name.
 */
object Probe {
    private val main = Handler(Looper.getMainLooper())
    private val lines = ArrayDeque<String>()
    var test = 0; private set
    var visible = false
    var changed: () -> Unit = {}
    private var last = 0L
    private var watching: ConnectivityManager.NetworkCallback? = null
    private var ticks = 0; private var names = 0; private var longestGap = 0L; private var events = 0; private var eventNames = 0

    private fun note(s: String) {
        val line = "${LocalTime.now().truncatedTo(ChronoUnit.SECONDS)}  $s"
        Log.i("LinkerProbe", line)
        lines.addLast(line); while (lines.size > 400) lines.removeFirst()
        changed()
    }

    fun begin(c: Context, n: Int) {
        end(c)
        test = n; ticks = 0; names = 0; longestGap = 0; events = 0; eventNames = 0; last = 0
        note("--- Test $n on Android ${Build.VERSION.RELEASE} (${Build.VERSION.SDK_INT}), ${Build.MANUFACTURER} ${Build.MODEL}")
        note("location allowed: ${c.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED}, " +
            "location on: ${Build.VERSION.SDK_INT < 28 || c.getSystemService(LocationManager::class.java).isLocationEnabled}")
        watching = callback { got -> 
            if (!visible) { events++; if (got) eventNames++ }
            note("network changed, ${where()}: name ${if (got) "yes" else "NO"}")
        }.also { register(c, it) }
        main.post(tick(c))
    }

    fun end(c: Context) {
        main.removeCallbacksAndMessages(null)
        watching?.let { runCatching { cm(c).unregisterNetworkCallback(it) } }
        watching = null
        if (test != 0) note(summary())
        test = 0
    }

    fun summary() = "Test $test, app not on screen: name in $names of $ticks looks, $eventNames of $events changes; longest pause ${longestGap / 1000} s (should be about 10)"

    fun text() = lines.joinToString("\n")

    private fun where() = if (visible) "on screen" else "not on screen"

    private fun tick(c: Context): Runnable = object : Runnable {
        override fun run() {
            val now = SystemClock.elapsedRealtime()
            val gap = if (last == 0L) 0 else now - last
            last = now
            val away = !visible
            // A fresh callback each time: Android decides anew whether this
            // app may see the name now.
            var answered = false
            lateinit var cb: ConnectivityManager.NetworkCallback
            cb = callback { got ->
                if (answered) return@callback
                answered = true
                runCatching { cm(c).unregisterNetworkCallback(cb) }
                @Suppress("DEPRECATION")
                val old = known(c.applicationContext.getSystemService(WifiManager::class.java).connectionInfo)
                if (away) { ticks++; if (got || old) names++; longestGap = maxOf(longestGap, gap) }
                note("${if (away) "not on screen" else "on screen"}: name ${if (got) "yes" else "NO"} (older way ${if (old) "yes" else "NO"}), ${gap / 1000} s since the last look")
            }
            register(c, cb)
            main.postDelayed({ if (!answered) { answered = true; runCatching { cm(c).unregisterNetworkCallback(cb) }; note("${where()}: no Wi-Fi") } }, 3000)
            main.postDelayed(this, TICK)
        }
    }

    private fun cm(c: Context) = c.getSystemService(ConnectivityManager::class.java)

    private fun known(i: WifiInfo?) = i?.ssid.let { !it.isNullOrEmpty() && it != "<unknown ssid>" && it != "\"\"" }

    private fun register(c: Context, cb: ConnectivityManager.NetworkCallback) = cm(c).registerNetworkCallback(
        NetworkRequest.Builder().addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN).build(),
        cb, main,
    )

    private fun callback(seen: (Boolean) -> Unit): ConnectivityManager.NetworkCallback {
        var net: Network? = null
        fun caps(n: Network, nc: NetworkCapabilities) {
            if (n == net) return // signal strength and the like
            net = n
            seen(Build.VERSION.SDK_INT >= 29 && known(nc.transportInfo as? WifiInfo))
        }
        return if (Build.VERSION.SDK_INT >= 31) object : ConnectivityManager.NetworkCallback(FLAG_INCLUDE_LOCATION_INFO) {
            override fun onCapabilitiesChanged(network: Network, nc: NetworkCapabilities) = caps(network, nc)
        } else object : ConnectivityManager.NetworkCallback() {
            override fun onCapabilitiesChanged(network: Network, nc: NetworkCapabilities) = caps(network, nc)
        }
    }
}

/** Does nothing: binding it keeps the app's process going. */
class Held : Service() {
    override fun onBind(intent: Intent?): IBinder = Binder()
}

/** A VPN that carries nothing: one unused private range, everything else bypasses it. */
class ProbeVpn : VpnService() {
    private var tun: ParcelFileDescriptor? = null
    private var held: ServiceConnection? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        release()
        val n = intent?.getIntExtra("test", 0) ?: 0
        if (n == 0) { stopForeground(STOP_FOREGROUND_REMOVE); stopSelf(); return START_NOT_STICKY }
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel("t", "Test", NotificationManager.IMPORTANCE_LOW))
        val note = Notification.Builder(this, "t").setSmallIcon(android.R.drawable.ic_menu_search).setContentTitle("Linker Wi-Fi test $n is running").build()
        var type = if (Build.VERSION.SDK_INT >= 34) ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED else 0
        if (n == 3 && Build.VERSION.SDK_INT >= 29) type = type or ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION
        if (Build.VERSION.SDK_INT >= 29 && type != 0) startForeground(1, note, type) else startForeground(1, note)
        tun = Builder().setSession("Linker Wi-Fi test").addAddress("10.111.222.1", 32).addRoute("10.111.222.0", 24)
            .allowFamily(OsConstants.AF_INET).allowFamily(OsConstants.AF_INET6).allowBypass().establish()
        if (n >= 2) {
            val sc = object : ServiceConnection {
                override fun onServiceConnected(name: ComponentName?, b: IBinder?) {}
                override fun onServiceDisconnected(name: ComponentName?) {}
            }
            var f = Context.BIND_AUTO_CREATE
            if (Build.VERSION.SDK_INT >= 29) f = f or Context.BIND_INCLUDE_CAPABILITIES
            if (bindService(Intent(this, Held::class.java), sc, f)) held = sc
        }
        return START_NOT_STICKY
    }

    private fun release() {
        held?.let { runCatching { unbindService(it) } }; held = null
        tun?.let { runCatching { it.close() } }; tun = null
    }

    override fun onRevoke() { release(); stopSelf() }
    override fun onDestroy() { release(); super.onDestroy() }
}

class ProbeActivity : Activity() {
    private lateinit var log: TextView
    private var pending = 0

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val col = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL; fitsSystemWindows = true; setPadding(32, 32, 32, 32) }
        fun button(s: String, f: () -> Unit) = col.addView(Button(this).apply { text = s; isAllCaps = false; setOnClickListener { f() } })
        col.addView(TextView(this).apply {
            text = "Join Wi-Fi first. For each test: start it, press Home, turn the screen off for 3 minutes, then turn Wi-Fi off and on once from the quick settings, wait 30 seconds and come back. " +
                "Allow location \"While using the app\". It turns off another VPN while it runs. It has no internet access and never notes the Wi-Fi's name."
        })
        button("Test 1: as Linker is today") { run(1) }
        button("Test 2: the VPN keeps the app running") { run(2) }
        button("Test 3: the same, with the location service type") { run(3) }
        button("Stop") { Probe.end(this); startService(Intent(this, ProbeVpn::class.java)) }
        button("Copy the results") { getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Linker Wi-Fi test", Probe.text())) }
        log = TextView(this).apply { textSize = 11f; setTextIsSelectable(true) }
        col.addView(ScrollView(this).apply { addView(log) }, LinearLayout.LayoutParams(-1, 0, 1f))
        setContentView(col)
    }

    private fun run(n: Int) {
        pending = n
        val ask = buildList {
            if (checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) != PackageManager.PERMISSION_GRANTED) {
                add(Manifest.permission.ACCESS_FINE_LOCATION); add(Manifest.permission.ACCESS_COARSE_LOCATION)
            }
        }
        if (ask.isNotEmpty()) requestPermissions(ask.toTypedArray(), 1) else vpn()
    }

    override fun onRequestPermissionsResult(code: Int, permissions: Array<out String>, results: IntArray) {
        if (checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED) vpn()
        else log.text = "Precise location was not allowed, so there is nothing to test."
    }

    private fun vpn() {
        val i = VpnService.prepare(this)
        if (i != null) @Suppress("DEPRECATION") startActivityForResult(i, 2) else go()
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(request: Int, result: Int, data: Intent?) { if (request == 2 && result == RESULT_OK) go() }

    private fun go() {
        startForegroundService(Intent(this, ProbeVpn::class.java).putExtra("test", pending))
        Probe.begin(applicationContext, pending)
    }

    override fun onStart() { super.onStart(); Probe.visible = true; Probe.changed = { log.text = tail() }; log.text = tail() }
    override fun onStop() { super.onStop(); Probe.visible = false; Probe.changed = {} }
    private fun tail() = (if (Probe.test != 0) Probe.summary() + "\n\n" else "") + Probe.text().lines().asReversed().joinToString("\n")
}
