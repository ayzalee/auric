package app.auric.chat.domain.model

/** Delivery/read state of a message, shown as ticks in the chat view. */
enum class MessageStatus {
    SENDING, SENT, DELIVERED, READ
}

enum class MessageKind {
    TEXT, IMAGE, AUDIO, VOICE
}

/** A person or group participant. All sample data is fictional. */
data class Contact(
    val id: String,
    val name: String,
    val about: String,
    val isOnline: Boolean = false,
    val isBusiness: Boolean = false,
    /** Hue (0..360) used for the deterministic avatar gradient. */
    val hue: Float = 170f,
)

/** One chat thread. Display data (last message, preview) is derived in the repository. */
data class Chat(
    val id: String,
    val contactId: String,
    val isGroup: Boolean = false,
    val isPinned: Boolean = false,
    val isArchived: Boolean = false,
    val isMuted: Boolean = false,
    val unreadCount: Int = 0,
)

data class Message(
    val id: String,
    val chatId: String,
    val senderId: String,
    val isFromMe: Boolean,
    val body: String,
    val timestampMillis: Long,
    val status: MessageStatus = MessageStatus.SENT,
    val kind: MessageKind = MessageKind.TEXT,
    val replyToId: String? = null,
    val isStarred: Boolean = false,
    /** Emoji reaction on this message, e.g. "❤️", or null when none. */
    val reaction: String? = null,
    /** Local content URI for an image message (from the system picker). */
    val mediaUri: String? = null,
    /** Length of a voice message in seconds; 0 for other kinds. */
    val durationSeconds: Int = 0,
)

data class StatusUpdate(
    val id: String,
    val contactId: String,
    val caption: String,
    val timestampMillis: Long,
    val isViewed: Boolean = false,
    val hue: Float = 170f,
)

enum class CallDirection { INCOMING, OUTGOING, MISSED }

data class CallLogEntry(
    val id: String,
    val contactId: String,
    val direction: CallDirection,
    val isVideo: Boolean,
    val timestampMillis: Long,
    /** Null for missed calls. */
    val durationSeconds: Int? = null,
)

/** Joined view used by the chat list: a chat plus everything the row needs. */
data class ChatPreview(
    val chat: Chat,
    val contact: Contact,
    val lastMessage: Message?,
    val isTyping: Boolean = false,
)

enum class ThemeMode { SYSTEM, LIGHT, DARK }

/** The signed-in user ("me"). Sample profile; editing it updates local state only. */
data class MyProfile(
    val name: String,
    val about: String,
    val phone: String,
)
