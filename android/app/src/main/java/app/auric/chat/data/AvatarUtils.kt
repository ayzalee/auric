package app.auric.chat.data

import androidx.compose.ui.graphics.Color
import kotlin.math.abs

/** Deterministic two-colour gradient for an avatar, derived from a hue. */
fun avatarGradient(hue: Float): Pair<Color, Color> {
    val h = ((hue % 360f) + 360f) % 360f
    val base = Color.hsl(h, 0.55f, 0.45f)
    val light = Color.hsl((h + 32f) % 360f, 0.65f, 0.62f)
    return base to light
}

/** Initials for an avatar circle, e.g. "Amara Chen" -> "AC". */
fun initialsFor(name: String): String {
    val parts = name.trim().split(Regex("\\s+")).filter { it.isNotEmpty() }
    return when {
        parts.isEmpty() -> "?"
        parts.size == 1 -> parts[0].take(2).uppercase()
        else -> "${parts[0].first()}${parts[1].first()}".uppercase()
    }
}

/** "3:42" for a call duration, or "—" when there is none. */
fun formatDuration(seconds: Int?): String {
    if (seconds == null) return "—"
    val m = seconds / 60
    val s = seconds % 60
    return "%d:%02d".format(m, s)
}

/** Stable hue from a string id, for contacts without an explicit hue. */
fun hueForId(id: String): Float = (abs(id.hashCode()) % 360).toFloat()
