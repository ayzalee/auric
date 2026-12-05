package app.auric.chat.data

import app.auric.chat.domain.model.CallLogEntry
import app.auric.chat.domain.model.Chat
import app.auric.chat.domain.model.ChatPreview
import app.auric.chat.domain.model.Contact
import app.auric.chat.domain.model.Message
import app.auric.chat.domain.model.MessageKind
import app.auric.chat.domain.model.MessageStatus
import app.auric.chat.domain.model.MyProfile
import app.auric.chat.domain.model.StatusUpdate
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.UUID
import kotlin.math.abs

/**
 * In-memory data source seeded with [SampleData].
 *
 * The store is the single source of truth for the UI. [AuricApp] loads a
 * Room snapshot into it on start ([restore]) and saves snapshots back to
 * Room whenever the flows change, so chats and messages survive a restart.
 * The repository API below is the seam a network implementation will plug
 * into later; screens and ViewModels only ever talk to the store.
 */
class InMemoryChatStore(now: Long = System.currentTimeMillis()) {

    private val _contacts = MutableStateFlow(SampleData.contacts(now))
    val contacts: StateFlow<List<Contact>> = _contacts.asStateFlow()

    private val _chats = MutableStateFlow(SampleData.chats())
    val chats: StateFlow<List<Chat>> = _chats.asStateFlow()

    private val _messagesByChat = MutableStateFlow(SampleData.messages(now))
    val messagesByChat: StateFlow<Map<String, List<Message>>> = _messagesByChat.asStateFlow()

    private val _statuses = MutableStateFlow(SampleData.statuses(now))
    val statuses: StateFlow<List<StatusUpdate>> = _statuses.asStateFlow()

    private val _calls = MutableStateFlow(SampleData.calls(now))
    val calls: StateFlow<List<CallLogEntry>> = _calls.asStateFlow()

    private val _myProfile = MutableStateFlow(SampleData.me)
    val myProfile: StateFlow<MyProfile> = _myProfile.asStateFlow()

    /** Chat ids whose contact is currently shown as typing. */
    private val _typingChatIds = MutableStateFlow<Set<String>>(emptySet())
    val typingChatIds: StateFlow<Set<String>> = _typingChatIds.asStateFlow()

    fun contactById(id: String): Contact? = _contacts.value.firstOrNull { it.id == id }

    fun chatById(id: String): Chat? = _chats.value.firstOrNull { it.id == id }

    fun messages(chatId: String): List<Message> = _messagesByChat.value[chatId].orEmpty()

    fun messageById(chatId: String, messageId: String): Message? =
        messages(chatId).firstOrNull { it.id == messageId }

    /** Build the joined chat-list rows, pinned first, then by latest message. */
    fun chatPreviews(): List<ChatPreview> {
        val contactsById = _contacts.value.associateBy { it.id }
        val typing = _typingChatIds.value
        return _chats.value.mapNotNull { chat ->
            val contact = contactsById[chat.contactId] ?: return@mapNotNull null
            val last = messages(chat.id).lastOrNull()
            ChatPreview(chat, contact, last, isTyping = chat.id in typing)
        }.sortedWith(
            compareByDescending<ChatPreview> { it.chat.isPinned }
                .thenByDescending { it.lastMessage?.timestampMillis ?: 0L },
        )
    }

    /** Append an outgoing message. Returns it so the caller can advance its status. */
    fun sendMessage(chatId: String, body: String, replyToId: String? = null): Message {
        val message = Message(
            id = UUID.randomUUID().toString(),
            chatId = chatId,
            senderId = SampleData.ME_ID,
            isFromMe = true,
            body = body,
            timestampMillis = System.currentTimeMillis(),
            status = MessageStatus.SENDING,
            replyToId = replyToId,
        )
        appendMessage(message)
        return message
    }

    /** Append an incoming message from a contact (used by the simulated reply). */
    fun receiveMessage(chatId: String, senderId: String, body: String): Message {
        val message = Message(
            id = UUID.randomUUID().toString(),
            chatId = chatId,
            senderId = senderId,
            isFromMe = false,
            body = body,
            timestampMillis = System.currentTimeMillis(),
            status = MessageStatus.DELIVERED,
        )
        appendMessage(message)
        _chats.update { chats ->
            chats.map { if (it.id == chatId) it.copy(unreadCount = it.unreadCount + 1) else it }
        }
        return message
    }

    fun updateMessageStatus(chatId: String, messageId: String, status: MessageStatus) {
        _messagesByChat.update { all ->
            val list = all[chatId].orEmpty()
            all + (chatId to list.map { if (it.id == messageId) it.copy(status = status) else it })
        }
    }

    fun markChatRead(chatId: String) {
        _chats.update { chats ->
            chats.map { if (it.id == chatId) it.copy(unreadCount = 0) else it }
        }
    }

    fun markChatUnread(chatId: String) {
        _chats.update { chats ->
            chats.map {
                if (it.id == chatId && it.unreadCount == 0) it.copy(unreadCount = 1) else it
            }
        }
    }

    fun togglePin(chatId: String) {
        _chats.update { chats ->
            chats.map { if (it.id == chatId) it.copy(isPinned = !it.isPinned) else it }
        }
    }

    fun toggleArchive(chatId: String) {
        _chats.update { chats ->
            chats.map { if (it.id == chatId) it.copy(isArchived = !it.isArchived) else it }
        }
    }

    fun toggleMute(chatId: String) {
        _chats.update { chats ->
            chats.map { if (it.id == chatId) it.copy(isMuted = !it.isMuted) else it }
        }
    }

    fun deleteChat(chatId: String) {
        _chats.update { chats -> chats.filterNot { it.id == chatId } }
        _messagesByChat.update { all -> all - chatId }
    }

    fun deleteMessage(chatId: String, messageId: String) {
        _messagesByChat.update { all ->
            all + (chatId to all[chatId].orEmpty().filterNot { it.id == messageId })
        }
    }

    fun toggleMessageStar(chatId: String, messageId: String) {
        _messagesByChat.update { all ->
            val list = all[chatId].orEmpty()
            all + (chatId to list.map { if (it.id == messageId) it.copy(isStarred = !it.isStarred) else it })
        }
    }

    fun setTyping(chatId: String, typing: Boolean) {
        _typingChatIds.update { ids ->
            if (typing) ids + chatId else ids - chatId
        }
    }

    fun markStatusViewed(statusId: String) {
        _statuses.update { list ->
            list.map { if (it.id == statusId) it.copy(isViewed = true) else it }
        }
    }

    fun addMyStatus(caption: String) {
        val status = StatusUpdate(
            id = UUID.randomUUID().toString(),
            contactId = SampleData.ME_ID,
            caption = caption,
            timestampMillis = System.currentTimeMillis(),
            isViewed = false,
            hue = 45f,
        )
        _statuses.update { listOf(status) + it }
    }

    fun updateMyProfile(name: String, about: String) {
        _myProfile.update { it.copy(name = name.trim(), about = about.trim()) }
    }

    /** Open (or create) a 1:1 chat with a contact and return its id. */
    fun ensureChat(contactId: String): String {
        val existing = _chats.value.firstOrNull { it.contactId == contactId && !it.isGroup }
        if (existing != null) return existing.id
        val chatId = "chat-${UUID.randomUUID()}"
        _chats.update { it + Chat(id = chatId, contactId = contactId) }
        _messagesByChat.update { it + (chatId to emptyList()) }
        return chatId
    }

    /** Append an outgoing image message picked from the system gallery. */
    fun sendImageMessage(chatId: String, mediaUri: String): Message {
        val message = Message(
            id = UUID.randomUUID().toString(),
            chatId = chatId,
            senderId = SampleData.ME_ID,
            isFromMe = true,
            body = "Photo",
            timestampMillis = System.currentTimeMillis(),
            status = MessageStatus.SENDING,
            kind = MessageKind.IMAGE,
            mediaUri = mediaUri,
        )
        appendMessage(message)
        return message
    }

    /** Append an outgoing voice message of [durationSeconds] seconds. */
    fun sendVoiceMessage(chatId: String, durationSeconds: Int): Message {
        val message = Message(
            id = UUID.randomUUID().toString(),
            chatId = chatId,
            senderId = SampleData.ME_ID,
            isFromMe = true,
            body = "Voice message",
            timestampMillis = System.currentTimeMillis(),
            status = MessageStatus.SENDING,
            kind = MessageKind.VOICE,
            durationSeconds = durationSeconds.coerceAtLeast(1),
        )
        appendMessage(message)
        return message
    }

    /** Toggle [emoji] as the reaction on a message (tap again to remove). */
    fun toggleReaction(chatId: String, messageId: String, emoji: String) {
        _messagesByChat.update { all ->
            val list = all[chatId].orEmpty()
            all + (chatId to list.map {
                if (it.id == messageId) {
                    it.copy(reaction = if (it.reaction == emoji) null else emoji)
                } else {
                    it
                }
            })
        }
    }

    /** Copy a message into another chat as a new outgoing message. */
    fun forwardMessage(sourceChatId: String, messageId: String, targetChatId: String): Message? {
        val source = messageById(sourceChatId, messageId) ?: return null
        if (chatById(targetChatId) == null) return null
        val copy = source.copy(
            id = UUID.randomUUID().toString(),
            chatId = targetChatId,
            senderId = SampleData.ME_ID,
            isFromMe = true,
            timestampMillis = System.currentTimeMillis(),
            status = MessageStatus.SENT,
            replyToId = null,
        )
        appendMessage(copy)
        return copy
    }

    /** Create a group chat from [memberIds] and return its chat id. */
    fun createGroup(name: String, memberIds: List<String>): String {
        val groupId = "g-${UUID.randomUUID()}"
        val groupContact = Contact(
            id = groupId,
            name = name.trim().ifEmpty { "New group" },
            about = "${memberIds.size} members",
            // Stable hue from the id (same formula as AvatarUtils.hueForId,
            // inlined so the store stays free of Compose dependencies).
            hue = (abs(groupId.hashCode()) % 360).toFloat(),
        )
        val chatId = "chat-${UUID.randomUUID()}"
        _contacts.update { it + groupContact }
        _chats.update { it + Chat(id = chatId, contactId = groupId, isGroup = true) }
        _messagesByChat.update { it + (chatId to emptyList()) }
        return chatId
    }

    /** Every starred message, newest first, with its chat and contact. */
    fun starredMessages(): List<StarredMessage> {
        val contactsById = _contacts.value.associateBy { it.id }
        val chatsById = _chats.value.associateBy { it.id }
        return _messagesByChat.value.entries
            .flatMap { (chatId, messages) ->
                messages.filter { it.isStarred }.mapNotNull { message ->
                    val chat = chatsById[chatId] ?: return@mapNotNull null
                    StarredMessage(message, chat, contactsById[chat.contactId])
                }
            }
            .sortedByDescending { it.message.timestampMillis }
    }

    /**
     * Replace the whole store contents — used once at startup by [AuricApp]
     * when a Room snapshot exists. All flows emit the restored data.
     */
    fun restore(
        contacts: List<Contact>,
        chats: List<Chat>,
        messagesByChat: Map<String, List<Message>>,
        statuses: List<StatusUpdate>,
        calls: List<CallLogEntry>,
        profile: MyProfile,
    ) {
        _contacts.value = contacts
        _chats.value = chats
        _messagesByChat.value = messagesByChat
        _statuses.value = statuses
        _calls.value = calls
        _myProfile.value = profile
    }

    private fun appendMessage(message: Message) {
        _messagesByChat.update { all ->
            all + (message.chatId to (all[message.chatId].orEmpty() + message))
        }
    }
}

/**
 * Pure chat-list filtering, kept separate so it is unit-testable without
 * Android. Matches the contact name, the group name, or the last message.
 */
fun filterPreviews(previews: List<ChatPreview>, query: String): List<ChatPreview> {
    val q = query.trim().lowercase()
    if (q.isEmpty()) return previews
    return previews.filter { preview ->
        preview.contact.name.lowercase().contains(q) ||
            preview.lastMessage?.body?.lowercase()?.contains(q) == true
    }
}

/** One starred message together with the chat (and contact) it belongs to. */
data class StarredMessage(
    val message: Message,
    val chat: Chat,
    val contact: Contact?,
)

/** App-wide single store instance. A future DI/backend step replaces this object. */
object ChatRepository {
    val store: InMemoryChatStore = InMemoryChatStore()
}
