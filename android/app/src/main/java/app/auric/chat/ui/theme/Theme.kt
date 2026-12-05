package app.auric.chat.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

private val LightColors = lightColorScheme(
    primary = AuricTeal,
    onPrimary = Color.White,
    primaryContainer = AuricTealContainer,
    onPrimaryContainer = AuricOnTealContainer,
    secondary = AuricGold,
    onSecondary = Color.White,
    secondaryContainer = AuricGoldContainer,
    onSecondaryContainer = AuricOnGoldContainer,
    tertiary = AuricSlate,
    onTertiary = Color.White,
    tertiaryContainer = AuricSlateContainer,
    onTertiaryContainer = Color(0xFF0E2A3F),
    background = LightBackground,
    onBackground = LightOnBackground,
    surface = LightSurface,
    onSurface = LightOnSurface,
    surfaceVariant = LightSurfaceVariant,
    onSurfaceVariant = LightOnSurfaceVariant,
    outline = LightOutline,
    error = ErrorLight,
)

private val DarkColors = darkColorScheme(
    primary = DarkTeal,
    onPrimary = DarkOnTeal,
    primaryContainer = DarkTealContainer,
    onPrimaryContainer = DarkOnTealContainer,
    secondary = DarkGold,
    onSecondary = DarkOnGold,
    secondaryContainer = DarkGoldContainer,
    onSecondaryContainer = DarkOnGoldContainer,
    tertiary = DarkSlate,
    onTertiary = Color(0xFF0E2A3F),
    tertiaryContainer = DarkSlateContainer,
    onTertiaryContainer = Color(0xFFD2E4F5),
    background = DarkBackground,
    onBackground = DarkOnBackground,
    surface = DarkSurface,
    onSurface = DarkOnSurface,
    surfaceVariant = DarkSurfaceVariant,
    onSurfaceVariant = DarkOnSurfaceVariant,
    outline = DarkOutline,
    error = ErrorDark,
)

/** Extra colours that are not part of the Material 3 scheme. */
data class AuricExtras(
    val chatBackground: Color,
    val outgoingBubble: Color,
    val incomingBubble: Color,
    val goldAccent: Color,
)

private val LightExtras = AuricExtras(
    chatBackground = LightChatBackground,
    outgoingBubble = LightOutgoingBubble,
    incomingBubble = LightIncomingBubble,
    goldAccent = AuricGoldBright,
)

private val DarkExtras = AuricExtras(
    chatBackground = DarkChatBackground,
    outgoingBubble = DarkOutgoingBubble,
    incomingBubble = DarkIncomingBubble,
    goldAccent = DarkGold,
)

val LocalAuricExtras = staticCompositionLocalOf { LightExtras }

@Composable
fun AuricTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    val colors: ColorScheme = if (darkTheme) DarkColors else LightColors
    val extras = if (darkTheme) DarkExtras else LightExtras
    CompositionLocalProvider(LocalAuricExtras provides extras) {
        MaterialTheme(
            colorScheme = colors,
            typography = AuricTypography,
            content = content,
        )
    }
}
