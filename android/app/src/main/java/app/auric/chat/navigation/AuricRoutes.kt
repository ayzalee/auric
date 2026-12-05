package app.auric.chat.navigation

/** Navigation routes for the single-activity app. */
object AuricRoutes {
    const val CHATS = "chats"
    const val CHAT_DETAIL = "chat/{chatId}"
    const val UPDATES = "updates"
    const val CALLS = "calls"
    const val SETTINGS = "settings"
    const val PROFILE = "profile"
    const val STATUS_VIEWER = "status/{statusId}"
    const val STARRED = "starred"

    fun chatDetail(chatId: String): String = "chat/$chatId"
    fun statusViewer(statusId: String): String = "status/$statusId"
}

/** Bottom-navigation destinations. */
enum class BottomDestination(
    val route: String,
    val label: String,
) {
    CHATS(AuricRoutes.CHATS, "Chats"),
    UPDATES(AuricRoutes.UPDATES, "Updates"),
    CALLS(AuricRoutes.CALLS, "Calls"),
    SETTINGS(AuricRoutes.SETTINGS, "Settings"),
}
