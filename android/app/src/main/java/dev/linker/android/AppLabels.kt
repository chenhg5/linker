package dev.linker.android

import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import java.util.concurrent.ConcurrentHashMap

/**
 * Names and icons of the apps behind connections, by package. Only apps
 * Linker may see are found (<queries>: apps with a launcher entry);
 * the others show their package name.
 */
class AppLabels(context: Context) {
    private val pm = context.packageManager
    private val labels = ConcurrentHashMap<String, String>()
    private val icons = ConcurrentHashMap<String, ImageBitmap>()
    private val missing = ConcurrentHashMap.newKeySet<String>()

    fun label(pkg: String): String? {
        labels[pkg]?.let { return it }
        if (pkg in missing) return null
        return try {
            pm.getApplicationLabel(pm.getApplicationInfo(pkg, 0)).toString().also { labels[pkg] = it }
        } catch (_: PackageManager.NameNotFoundException) {
            missing.add(pkg)
            null
        }
    }

    fun icon(pkg: String, sizePx: Int): ImageBitmap? {
        icons[pkg]?.let { return it }
        if (pkg in missing) return null
        return try {
            val d = pm.getApplicationIcon(pkg)
            val b = Bitmap.createBitmap(sizePx, sizePx, Bitmap.Config.ARGB_8888)
            d.setBounds(0, 0, sizePx, sizePx)
            d.draw(Canvas(b))
            b.asImageBitmap().also { icons[pkg] = it }
        } catch (_: PackageManager.NameNotFoundException) {
            missing.add(pkg)
            null
        }
    }
}
