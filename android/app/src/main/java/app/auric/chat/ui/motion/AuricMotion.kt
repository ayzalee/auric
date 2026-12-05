package app.auric.chat.ui.motion

import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.plus
import androidx.compose.animation.scaleIn
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically

/**
 * Auric motion language: soft springs for anything the user touches
 * (nav, bubbles, toggles) and short eased tweens for state changes.
 * Everything here is original Auric design — no system defaults copied
 * from another client.
 */
object AuricMotion {

    /** Bouncy spring for taps, the bottom-nav indicator and message entry. */
    fun <T> springBouncy() = spring<T>(
        dampingRatio = Spring.DampingRatioMediumBouncy,
        stiffness = Spring.StiffnessMediumLow,
    )

    /** Gentle spring for list rows and layout shifts. */
    fun <T> springGentle() = spring<T>(
        dampingRatio = Spring.DampingRatioNoBouncy,
        stiffness = Spring.StiffnessMedium,
    )

    /** Quick fade/slide for screens and dialogs. */
    fun <T> tweenFast() = tween<T>(durationMillis = 180)

    /** Standard content transition. */
    fun <T> tweenMedium() = tween<T>(durationMillis = 280)

    /** How long one status page plays in the status viewer. */
    const val STATUS_PAGE_MS = 5_000

    /** A sent/received bubble rises a touch and fades in. */
    fun messageEnter(): EnterTransition =
        fadeIn(animationSpec = tween(220)) +
            slideInVertically(
                animationSpec = springBouncy(),
                initialOffsetY = { it / 3 },
            ) +
            scaleIn(
                animationSpec = springBouncy(),
                initialScale = 0.96f,
            )

    fun messageExit(): ExitTransition =
        fadeOut(animationSpec = tween(160)) +
            slideOutVertically(animationSpec = tween(160)) { it / 4 }

    /** Chat-list rows cross-fade when the list changes. */
    fun listContentEnter(): EnterTransition = fadeIn(animationSpec = tween(220))
}
