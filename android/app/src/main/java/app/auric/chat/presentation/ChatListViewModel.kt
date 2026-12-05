package app.auric.chat.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.auric.chat.data.ChatRepository
import app.auric.chat.data.filterPreviews
import app.auric.chat.domain.model.ChatPreview
import app.auric.chat.domain.model.ThemeMode
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update

/**
 * App settings kept in memory for this build. They apply immediately
 * (including the theme) but are not persisted to disk yet — DataStore
 * persistence is a planned next step, noted in the README.
 */
object SettingsStore {
    private val _themeMode = MutableStateFlow(ThemeMode.SYSTEM)
    val themeMode: StateFlow<ThemeMode> = _themeMode.asStateFlow()

    private val _notificationsEnabled = MutableStateFlow(true)
    val notificationsEnabled: StateFlow<Boolean> = _notificationsEnabled.asStateFlow()

    private val _readReceiptsEnabled = MutableStateFlow(true)
    val readReceiptsEnabled: StateFlow<Boolean> = _readReceiptsEnabled.asStateFlow()

    private val _enterToSend = MutableStateFlow(false)
    val enterToSend: StateFlow<Boolean> = _enterToSend.asStateFlow()

    fun setThemeMode(mode: ThemeMode) { _themeMode.value = mode }
    fun setNotifications(enabled: Boolean) { _notificationsEnabled.value = enabled }
    fun setReadReceipts(enabled: Boolean) { _readReceiptsEnabled.value = enabled }
    fun setEnterToSend(enabled: Boolean) { _enterToSend.value = enabled }
}

class ChatListViewModel : ViewModel() {
    private val store = ChatRepository.store

    private val _query = MutableStateFlow("")
    val query: StateFlow<String> = _query.asStateFlow()

    private val _showArchived = MutableStateFlow(false)
    val showArchived: StateFlow<Boolean> = _showArchived.asStateFlow()

    /** Visible (non-archived, or archived when toggled) chat rows, search-filtered. */
    val previews: StateFlow<List<ChatPreview>> = combine(
        combine(store.chats, store.contacts, store.messagesByChat, store.typingChatIds) { _, _, _, _ ->
            store.chatPreviews()
        },
        _query,
        _showArchived,
    ) { all, query, showArchived ->
        val visible = all.filter { it.chat.isArchived == showArchived }
        filterPreviews(visible, query)
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val archivedCount: StateFlow<Int> = store.chats.map { chats ->
        chats.count { it.isArchived }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), 0)

    val totalUnread: StateFlow<Int> = store.chats.map { chats ->
        chats.filterNot { it.isArchived }.sumOf { it.unreadCount }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), 0)

    fun onQueryChange(query: String) { _query.value = query }
    fun toggleShowArchived() { _showArchived.update { !it } }
    fun togglePin(chatId: String) = store.togglePin(chatId)
    fun toggleArchive(chatId: String) = store.toggleArchive(chatId)
    fun toggleMute(chatId: String) = store.toggleMute(chatId)
    fun markRead(chatId: String) = store.markChatRead(chatId)
    fun markUnread(chatId: String) = store.markChatUnread(chatId)
    fun deleteChat(chatId: String) = store.deleteChat(chatId)
    fun ensureChat(contactId: String): String = store.ensureChat(contactId)
    fun allContacts() = store.contacts.value
}
