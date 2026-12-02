package dev.linker.android.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

// The desktop app's colours (web/src/index.css): mist-blue accent, and the
// latency greens, ambers and reds.
private val Light = lightColorScheme(
    primary = Color(116, 140, 164),
    onPrimary = Color.White,
    primaryContainer = Color(222, 229, 236),
    onPrimaryContainer = Color(18, 18, 20),
    // Selected segments and the bottom bar's indicator use these.
    secondaryContainer = Color(222, 229, 236),
    onSecondaryContainer = Color(18, 18, 20),
    background = Color(246, 246, 247),
    onBackground = Color(18, 18, 20),
    surface = Color(246, 246, 247),
    onSurface = Color(18, 18, 20),
    surfaceContainer = Color(255, 255, 255),
    error = Color(192, 98, 88),
)

private val Dark = darkColorScheme(
    primary = Color(152, 174, 198),
    onPrimary = Color(10, 10, 11),
    primaryContainer = Color(44, 52, 62),
    onPrimaryContainer = Color(236, 236, 238),
    secondaryContainer = Color(44, 52, 62),
    onSecondaryContainer = Color(236, 236, 238),
    background = Color(10, 10, 11),
    onBackground = Color(236, 236, 238),
    surface = Color(10, 10, 11),
    onSurface = Color(236, 236, 238),
    surfaceContainer = Color(24, 24, 27),
    error = Color(222, 136, 124),
)

/** Latency colours: good, warn, bad. */
data class Tones(val good: Color, val warn: Color, val bad: Color)

private val LightTones = Tones(Color(92, 150, 112), Color(190, 146, 80), Color(192, 98, 88))
private val DarkTones = Tones(Color(132, 186, 150), Color(218, 182, 118), Color(222, 136, 124))

val LocalTones = staticCompositionLocalOf { LightTones }

@Composable
fun LinkerTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    androidx.compose.runtime.CompositionLocalProvider(LocalTones provides if (dark) DarkTones else LightTones) {
        MaterialTheme(colorScheme = if (dark) Dark else Light, content = content)
    }
}
