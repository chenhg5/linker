package dev.linker.android

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import dev.linker.linkerkit.Linkerkit
import dev.linker.linkerkit.Manager

/**
 * Linker's app process. The daemon (mobile/linkerkit Manager) is created on
 * first use only, so the VPN process (:vpn), which runs the same Application
 * class, never starts one.
 */
class LinkerApplication : Application() {
    val manager: Manager by lazy {
        Linkerkit.newManager(filesDir.absolutePath, LinkerHost(this)).also { m ->
            // Linker reads the network again when it changes (it no longer
            // polls the interfaces, which Android does not let apps list).
            NetworkInfo.watch(this) { m.networkChanged() }
        }
    }

    override fun onCreate() {
        super.onCreate()
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL_VPN, getString(R.string.channel_vpn), NotificationManager.IMPORTANCE_LOW),
        )
    }

    companion object {
        const val CHANNEL_VPN = "vpn"
    }
}
