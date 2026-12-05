package app.auric.chat.data

import app.auric.chat.domain.model.CallDirection
import app.auric.chat.domain.model.CallLogEntry
import app.auric.chat.domain.model.Chat
import app.auric.chat.domain.model.Contact
import app.auric.chat.domain.model.Message
import app.auric.chat.domain.model.MessageKind
import app.auric.chat.domain.model.MessageStatus
import app.auric.chat.domain.model.MyProfile
import app.auric.chat.domain.model.StatusUpdate

/**
 * Clearly marked SAMPLE DATA. Every contact, message, status and call below
 * is fictional and exists only so the UI can be exercised without a backend.
 * No real WhatsApp data is bundled. When the Go backend is connected
 * (see README), this file is replaced by a network repository.
 */
object SampleData {
    const val ME_ID = "me"

    val me = MyProfile(
        name = "Avery Lindqvist",
        about = "Building Auric — say hello!",
        phone = "+1 555 010 2030",
    )

    private const val MINUTE = 60_000L
    private const val HOUR = 60 * MINUTE

    fun contacts(now: Long): List<Contact> = listOf(
        Contact("c-amara", "Amara Chen", "Coffee first, then code.", isOnline = true, hue = 160f),
        Contact("c-jonas", "Jonas Weber", "On the trail most weekends.", isOnline = true, hue = 210f),
        Contact("c-priya", "Priya Nair", "Product designer · Lisbon", isOnline = false, hue = 280f),
        Contact("c-diego", "Diego Fuentes", "¡Hola desde Madrid!", isOnline = true, hue = 20f),
        Contact("c-sofia", "Sofia Marino", "Baking, books, bicycles.", isOnline = false, hue = 330f),
        Contact("c-kenji", "Kenji Tanaka", "Photography and ramen.", isOnline = false, hue = 45f),
        Contact("c-layla", "Layla Haddad", "Architect · Beirut", isOnline = true, hue = 190f),
        Contact("c-omar", "Omar Farouk", "Marathon training 🏃", isOnline = false, hue = 100f),
        Contact("c-elena", "Elena Petrova", "Cellist · Berlin", isOnline = false, hue = 260f),
        Contact("c-marcus", "Marcus Webb", "Aurora Books — owner", isOnline = false, isBusiness = true, hue = 35f),
        Contact("c-hikers", "Weekend Hikers", "12 members", isOnline = false, hue = 140f),
    )

    fun chats(): List<Chat> = listOf(
        Chat("chat-amara", "c-amara", isPinned = true, unreadCount = 2),
        Chat("chat-hikers", "c-hikers", isGroup = true, unreadCount = 5),
        Chat("chat-jonas", "c-jonas", unreadCount = 1),
        Chat("chat-priya", "c-priya"),
        Chat("chat-diego", "c-diego", isMuted = true),
        Chat("chat-sofia", "c-sofia"),
        Chat("chat-kenji", "c-kenji", isArchived = true),
        Chat("chat-layla", "c-layla"),
        Chat("chat-omar", "c-omar"),
        Chat("chat-elena", "c-elena"),
        Chat("chat-marcus", "c-marcus"),
    )

    fun messages(now: Long): Map<String, List<Message>> {
        fun m(
            id: String,
            chatId: String,
            senderId: String,
            fromMe: Boolean,
            body: String,
            agoMillis: Long,
            status: MessageStatus = MessageStatus.READ,
            kind: MessageKind = MessageKind.TEXT,
        ) = Message(id, chatId, senderId, fromMe, body, now - agoMillis, status, kind)

        return mapOf(
            "chat-amara" to listOf(
                m("m-a1", "chat-amara", "c-amara", false, "Morning! Did you see the new Auric mockups?", 3 * HOUR),
                m("m-a2", "chat-amara", ME_ID, true, "Just opened them — the gold on teal looks great.", 3 * HOUR - 4 * MINUTE),
                m("m-a3", "chat-amara", "c-amara", false, "Right? I tweaked the chat bubbles to be a touch softer.", 2 * HOUR),
                m("m-a4", "chat-amara", ME_ID, true, "Ship it. Can we also try a slightly warmer paper background?", 2 * HOUR - 10 * MINUTE),
                m("m-a5", "chat-amara", "c-amara", false, "On it. Sending a new version before lunch.", 12 * MINUTE),
                m("m-a6", "chat-amara", "c-amara", false, "Also — are we still on for the design review at 3?", 4 * MINUTE),
            ),
            "chat-hikers" to listOf(
                m("m-h1", "chat-hikers", "c-jonas", false, "Trailhead at 7am on Saturday, who's in?", 5 * HOUR),
                m("m-h2", "chat-hikers", ME_ID, true, "I'm in! Bringing extra water this time.", 5 * HOUR - 8 * MINUTE),
                m("m-h3", "chat-hikers", "c-layla", false, "Count me in. Forecast says clear skies.", 4 * HOUR),
                m("m-h4", "chat-hikers", "c-omar", false, "I'll bring the trail mix. Someone bring a first-aid kit?", 40 * MINUTE),
                m("m-h5", "chat-hikers", "c-jonas", false, "Already packed. See you all at the north gate.", 18 * MINUTE),
            ),
            "chat-jonas" to listOf(
                m("m-j1", "chat-jonas", "c-jonas", false, "Summit photos are up! That sunrise was unreal.", 50 * MINUTE),
                m("m-j2", "chat-jonas", ME_ID, true, "Those colours… definitely framing one of these.", 45 * MINUTE),
                m("m-j3", "chat-jonas", "c-jonas", false, "Next trip: the coastal path in October?", 25 * MINUTE),
            ),
            "chat-priya" to listOf(
                m("m-p1", "chat-priya", "c-priya", false, "Lisbon in September was the right call.", 26 * HOUR),
                m("m-p2", "chat-priya", ME_ID, true, "Send me the café list when you get a chance!", 25 * HOUR),
                m("m-p3", "chat-priya", "c-priya", false, "Done — check your inbox, it's a long one 😄", 25 * HOUR),
            ),
            "chat-diego" to listOf(
                m("m-d1", "chat-diego", "c-diego", false, "El partido de anoche fue increíble!", 30 * HOUR),
                m("m-d2", "chat-diego", ME_ID, true, "I watched the highlights — that last goal!", 29 * HOUR),
            ),
            "chat-sofia" to listOf(
                m("m-s1", "chat-sofia", "c-sofia", false, "Sourdough attempt #4 finally worked 🎉", 2 * 24 * HOUR, kind = MessageKind.IMAGE),
                m("m-s2", "chat-sofia", ME_ID, true, "Look at that crumb! Save me a slice next time.", 2 * 24 * HOUR - 30 * MINUTE),
            ),
            "chat-kenji" to listOf(
                m("m-k1", "chat-kenji", "c-kenji", false, "Ramen crawl this Friday? I found a new spot.", 4 * 24 * HOUR),
                m("m-k2", "chat-kenji", ME_ID, true, "Yes please. 7pm works for me.", 4 * 24 * HOUR - 2 * HOUR),
            ),
            "chat-layla" to listOf(
                m("m-l1", "chat-layla", "c-layla", false, "The pavilion sketches are ready for review.", 6 * HOUR),
                m("m-l2", "chat-layla", ME_ID, true, "Beautiful work. The courtyard light is perfect.", 5 * HOUR),
            ),
            "chat-omar" to listOf(
                m("m-o1", "chat-omar", "c-omar", false, "New PB today — 3:42 marathon!", 8 * HOUR),
                m("m-o2", "chat-omar", ME_ID, true, "Incredible! Congratulations, that's huge.", 7 * HOUR),
            ),
            "chat-elena" to listOf(
                m("m-e1", "chat-elena", "c-elena", false, "Rehearsal ran late, but the new piece is coming together.", 9 * HOUR),
                m("m-e2", "chat-elena", ME_ID, true, "Can't wait to hear it live on Friday.", 8 * HOUR),
            ),
            "chat-marcus" to listOf(
                m("m-m1", "chat-marcus", "c-marcus", false, "Your order from Aurora Books has shipped 📚", 10 * HOUR),
                m("m-m2", "chat-marcus", ME_ID, true, "Thanks! Looking forward to it.", 9 * HOUR),
            ),
        )
    }

    fun statuses(now: Long): List<StatusUpdate> = listOf(
        StatusUpdate("st-amara", "c-amara", "Golden hour over the harbour 🌅", now - 2 * HOUR, hue = 160f),
        StatusUpdate("st-jonas", "c-jonas", "Summit day! 2,400m and counting.", now - 5 * HOUR, hue = 210f),
        StatusUpdate("st-layla", "c-layla", "Site visit — the concrete is curing nicely.", now - 8 * HOUR, hue = 190f),
        StatusUpdate("st-diego", "c-diego", "Match night with friends ⚽", now - 26 * HOUR, isViewed = true, hue = 20f),
        StatusUpdate("st-sofia", "c-sofia", "Fresh out of the oven 🍞", now - 30 * HOUR, isViewed = true, hue = 330f),
    )

    fun calls(now: Long): List<CallLogEntry> = listOf(
        CallLogEntry("call-1", "c-amara", CallDirection.OUTGOING, true, now - 3 * HOUR, 12 * 60 + 24),
        CallLogEntry("call-2", "c-jonas", CallDirection.MISSED, false, now - 6 * HOUR, null),
        CallLogEntry("call-3", "c-layla", CallDirection.INCOMING, true, now - 9 * HOUR, 4 * 60 + 2),
        CallLogEntry("call-4", "c-diego", CallDirection.OUTGOING, false, now - 26 * HOUR, 8 * 60 + 41),
        CallLogEntry("call-5", "c-omar", CallDirection.MISSED, true, now - 30 * HOUR, null),
        CallLogEntry("call-6", "c-priya", CallDirection.INCOMING, false, now - 2 * 24 * HOUR, 22 * 60 + 10),
        CallLogEntry("call-7", "c-elena", CallDirection.OUTGOING, true, now - 3 * 24 * HOUR, 6 * 60 + 33),
        CallLogEntry("call-8", "c-marcus", CallDirection.INCOMING, false, now - 4 * 24 * HOUR, 2 * 60 + 5),
    )
}
