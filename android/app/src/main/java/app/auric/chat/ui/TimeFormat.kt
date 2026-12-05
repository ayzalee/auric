package app.auric.chat.ui

import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

private fun timeFormat() = SimpleDateFormat("HH:mm", Locale.getDefault())
private fun weekdayFormat() = SimpleDateFormat("EEEE", Locale.getDefault())
private fun dateFormat() = SimpleDateFormat("dd/MM/yyyy", Locale.getDefault())

/** "14:32" for a message timestamp. */
fun formatMessageTime(timestampMillis: Long): String =
    timeFormat().format(Date(timestampMillis))

/** Chat-list time: today -> "14:32", yesterday -> "Yesterday", this week -> weekday, else date. */
fun formatChatTime(timestampMillis: Long): String {
    val now = Calendar.getInstance()
    val then = Calendar.getInstance().apply { timeInMillis = timestampMillis }
    val isToday = now.get(Calendar.YEAR) == then.get(Calendar.YEAR) &&
        now.get(Calendar.DAY_OF_YEAR) == then.get(Calendar.DAY_OF_YEAR)
    if (isToday) return timeFormat().format(Date(timestampMillis))
    val yesterday = Calendar.getInstance().apply { add(Calendar.DAY_OF_YEAR, -1) }
    val isYesterday = yesterday.get(Calendar.YEAR) == then.get(Calendar.YEAR) &&
        yesterday.get(Calendar.DAY_OF_YEAR) == then.get(Calendar.DAY_OF_YEAR)
    if (isYesterday) return "Yesterday"
    val daysAgo = ((now.timeInMillis - timestampMillis) / 86_400_000L).toInt()
    if (daysAgo in 2..6) return weekdayFormat().format(Date(timestampMillis))
    return dateFormat().format(Date(timestampMillis))
}
