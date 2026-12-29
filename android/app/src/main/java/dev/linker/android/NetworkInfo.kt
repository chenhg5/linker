package dev.linker.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.Handler
import android.os.Looper
import org.json.JSONArray
import org.json.JSONObject
import java.net.Inet4Address

/**
 * The phone's physical network (not Linker's VPN) for the daemon: network
 * policies and SUBNET rules (Host.networkJSON, internal/netinfo.Snapshot),
 * and a callback when it changes (Manager.networkChanged).
 */
object NetworkInfo {
    /** The best physical network, as [watch] last heard; null before that and while there is none. */
    @Volatile
    private var best: Network? = null

    private fun request(): NetworkRequest = NetworkRequest.Builder()
        .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
        .build()

    /** The best non-VPN network with internet, or null. */
    private fun physical(cm: ConnectivityManager): Network? {
        cm.activeNetwork?.let { n ->
            val caps = cm.getNetworkCapabilities(n)
            if (caps != null && !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return n
        }
        // With the VPN up, the active network is the VPN: use what it runs
        // on. Mobile data can stay up beside Wi-Fi, so not just any network.
        best?.let { if (cm.getNetworkCapabilities(it) != null) return it }
        @Suppress("DEPRECATION")
        return cm.allNetworks.mapNotNull { n -> cm.getNetworkCapabilities(n)?.let { n to it } }
            .filter { (_, caps) ->
                !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) &&
                    caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            }
            .maxByOrNull { (_, caps) ->
                (if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) 2 else 0) +
                    (if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) 0 else 1)
            }?.first
    }

    /** internal/netinfo.Snapshot as JSON; "" when there is no network. */
    fun snapshotJSON(context: Context): String {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        val n = physical(cm) ?: return ""
        val caps = cm.getNetworkCapabilities(n)
        val lp = cm.getLinkProperties(n) ?: return ""
        val o = JSONObject()
        lp.interfaceName?.let { o.put("interface", it) }
        o.put(
            "type",
            when {
                caps == null -> "other"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "wifi"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "ethernet"
                else -> "other"
            },
        )
        val addrs = JSONArray()
        for (la in lp.linkAddresses) {
            val a = la.address
            if (a.isLinkLocalAddress || a.isLoopbackAddress) continue
            addrs.put("${a.hostAddress?.substringBefore('%')}/${la.prefixLength}")
        }
        if (addrs.length() > 0) o.put("addrs", addrs)
        // The IPv4 default route's gateway.
        lp.routes.firstOrNull { it.isDefaultRoute && it.gateway is Inet4Address }?.gateway?.hostAddress
            ?.let { o.put("gateway", it) }
        // Wi-Fi names need location permission on Android: not read (#615).
        return o.toString()
    }

    /** Calls changed whenever the physical network changes, until unregistered. */
    fun watch(context: Context, changed: () -> Unit): ConnectivityManager.NetworkCallback {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                best = network
                changed()
            }

            override fun onLost(network: Network) {
                if (best == network) best = null
                changed()
            }

            override fun onLinkPropertiesChanged(network: Network, lp: android.net.LinkProperties) = changed()
        }
        if (Build.VERSION.SDK_INT >= 31) {
            cm.registerBestMatchingNetworkCallback(request(), cb, Handler(Looper.getMainLooper()))
        } else {
            cm.requestNetwork(request(), cb)
        }
        return cb
    }
}
