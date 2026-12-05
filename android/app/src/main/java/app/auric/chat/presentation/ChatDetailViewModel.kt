package app.auric.chat.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.auric.chat.data.ChatRepository
import app.auric.chat.domain.model.Chat
import app.auric.chat.domain.model.Contact
import app.auric.chat.domain.model.Message
import app.auric.chat.domain.model.MessageStatus
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/**
 * One open chat. Sending appends a message locally and advances its ticks
 * (sending → sent → delivered → read). A simulated contact reply follows,
 * with a typing indicator first — this is local sample behaviour, not a
 * network round-trip; the real backend will replace it (see README).
 */
class ChatDetailViewModel(private val chatId: String) : ViewModel() {
    private val store = ChatRepository.store

    val chat: StateFlow<Chat?> = store.chats.map { chats ->
        chats.firstOrNull { it.id == chatId }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), store.chatById(chatId))

    val contact: StateFlow<Contact?> = combine(store.contacts, store.chats) { contacts, chats ->
        val chat = chats.firstOrNull { it.id == chatId } ?: return@combine null
        contacts.firstOrNull { it.id == chat.contactId }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    val messages: StateFlow<List<Message>> = store.messagesByChat.map { all ->
        all[chatId].orEmpty()
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), store.messages(chatId))

    val isTyping: StateFlow<Boolean> = store.typingChatIds.map { typing ->
        chatId in typing
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), false)

    private val _replyTo = MutableStateFlow<Message?>(null)
    val replyTo: StateFlow<Message?> = _replyTo.asStateFlow()

    init {
        // Opening a chat marks it read — the unread badge clears.
        store.markChatRead(chatId)
    }

    fun setReplyTo(message: Message?) { _replyTo.value = message }

    fun sendMessage(body: String) {
        val text = body.trim()
        if (text.isEmpty()) return
        val replyToId = _replyTo.value?.id
        _replyTo.value = null
        val sent = store.sendMessage(chatId, text, replyToId)
        viewModelScope.launch {
            advanceTicks(sent)
            simulateReply(text)
        }
    }

    /** Send an image picked from the gallery; ticks advance, no auto-reply. */
    fun sendImage(mediaUri: String) {
        val sent = store.sendImageMessage(chatId, mediaUri)
        viewModelScope.launch { advanceTicks(sent) }
    }

    /** Send a recorded voice message; ticks advance, no auto-reply. */
    fun sendVoice(durationSeconds: Int) {
        val sent = store.sendVoiceMessage(chatId, durationSeconds)
        viewModelScope.launch { advanceTicks(sent) }
    }

    private suspend fun advanceTicks(sent: Message) {
        delay(400)
        store.updateMessageStatus(chatId, sent.id, MessageStatus.SENT)
        delay(700)
        store.updateMessageStatus(chatId, sent.id, MessageStatus.DELIVERED)
        delay(1_200)
        store.updateMessageStatus(chatId, sent.id, MessageStatus.READ)
    }

    private suspend fun simulateReply(sentText: String) {
        val chat = store.chatById(chatId) ?: return
        val contact = store.contactById(chat.contactId) ?: return
        store.setTyping(chatId, true)
        delay(1_400)
        store.setTyping(chatId, false)
        store.receiveMessage(chatId, contact.id, cannedReply(sentText))
    }

    private fun cannedReply(sentText: String): String {
        val lower = sentText.lowercase()
        return when {
            "?" in sentText -> "Good question — let me think about that and get back to you."
            lower.contains("thank") -> "Anytime! Happy to help."
            lower.contains("hello") || lower.contains("hi") || lower.contains("hey") ->
                "Hey! Great to hear from you."
            lower.contains("tomorrow") || lower.contains("saturday") || lower.contains("sunday") ->
                "That works for me — let's lock it in."
            else -> "Sounds good! Let's catch up properly soon."
        }
    }

    fun toggleStar(messageId: String) = store.toggleMessageStar(chatId, messageId)
    fun toggleReaction(messageId: String, emoji: String) =
        store.toggleReaction(chatId, messageId, emoji)

    fun forwardMessage(messageId: String, targetChatId: String) =
        store.forwardMessage(chatId, messageId, targetChatId)

    /** All chats, for the forward picker. */
    fun allChatPreviews() = store.chatPreviews()
    fun deleteMessage(messageId: String) = store.deleteMessage(chatId, messageId)
    fun messageById(id: String): Message? = store.messageById(chatId, id)
    fun contactById(id: String): Contact? = store.contactById(id)
}
