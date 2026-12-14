package io.vpangn.app.ui.theme

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import io.vpangn.app.data.models.VPangNConstants
import io.vpangn.app.viewmodel.AppThemeMode

/**
 * VPangN（唯鵬鵬）Semantic Status Color Palette — unified 1:1 with Windows Fluent 2 UI.
 */
object VPangNSemanticColors {
    val DisconnectedSlate = Color(0xFF64748B)
    val DisconnectedDeep = Color(0xFF334155)
    val WarpAmber = Color(0xFFF59E0B)
    val WarpAmberWarm = Color(0xFFD97706)
    val ElectricBlue = Color(0xFF0EA5E9)
    val EmeraldGreen = Color(0xFF10B981)
    val DangerRed = Color(0xFFEF4444)

    fun accentForSemanticState(semanticState: String): Color = when (semanticState) {
        VPangNConstants.SEMANTIC_WARP_PROTECTED -> WarpAmber
        VPangNConstants.SEMANTIC_NODE_ACCELERATED -> EmeraldGreen
        else -> DisconnectedSlate
    }

    fun secondaryAccentForSemanticState(semanticState: String): Color = when (semanticState) {
        VPangNConstants.SEMANTIC_WARP_PROTECTED -> WarpAmberWarm
        VPangNConstants.SEMANTIC_NODE_ACCELERATED -> ElectricBlue
        else -> DisconnectedDeep
    }
}

private val VPangNDarkColorScheme = darkColorScheme(
    primary = Color(0xFF38BDF8),
    onPrimary = Color(0xFF082F49),
    primaryContainer = Color(0xFF0C4A6E),
    onPrimaryContainer = Color(0xFFE0F2FE),
    secondary = Color(0xFF34D399),
    onSecondary = Color(0xFF064E3B),
    secondaryContainer = Color(0xFF065F46),
    onSecondaryContainer = Color(0xFFD1FAE5),
    tertiary = Color(0xFFFBBF24),
    background = Color(0xFF0B1120),
    surface = Color(0xFF0F172A),
    surfaceVariant = Color(0xFF1E293B),
    onBackground = Color(0xFFF1F5F9),
    onSurface = Color(0xFFF1F5F9),
    onSurfaceVariant = Color(0xFF94A3B8)
)

private val VPangNLightColorScheme = lightColorScheme(
    primary = Color(0xFF0284C7),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFE0F2FE),
    onPrimaryContainer = Color(0xFF0C4A6E),
    secondary = Color(0xFF059669),
    onSecondary = Color.White,
    secondaryContainer = Color(0xFFD1FAE5),
    onSecondaryContainer = Color(0xFF065F46),
    tertiary = Color(0xFFD97706),
    background = Color(0xFFF8FAFC),
    surface = Color(0xFFFFFFFF),
    surfaceVariant = Color(0xFFF1F5F9),
    onBackground = Color(0xFF0F172A),
    onSurface = Color(0xFF0F172A),
    onSurfaceVariant = Color(0xFF475569)
)

@Composable
fun VPangNTheme(
    themeMode: AppThemeMode = AppThemeMode.SYSTEM,
    dynamicColor: Boolean = true,
    content: @Composable () -> Unit
) {
    val darkTheme = when (themeMode) {
        AppThemeMode.DARK -> true
        AppThemeMode.LIGHT -> false
        AppThemeMode.SYSTEM -> isSystemInDarkTheme()
    }

    val colorScheme = when {
        dynamicColor && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> {
            val ctx = LocalContext.current
            if (darkTheme) dynamicDarkColorScheme(ctx) else dynamicLightColorScheme(ctx)
        }
        darkTheme -> VPangNDarkColorScheme
        else -> VPangNLightColorScheme
    }

    MaterialTheme(
        colorScheme = colorScheme,
        content = content
    )
}
