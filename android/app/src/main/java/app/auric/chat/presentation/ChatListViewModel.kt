package app.auric.chat.presentation

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.auric.chat.data.ChatRepository
import app.auric.chat.data.filterPreviews
import app.auric.chat.domain.model.ChatPreview
import app.auric.chat.domain.model.ThemeMode
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

private val Context.auricSettingsDataStore: DataStore<Preferences> by preferencesDataStore(
    name = "auric_settings",
)

/**
 * App settings persisted with DataStore Preferences, so the theme and
 * toggles survive app restarts. The public API is unchanged from 0.1.0
 * (StateFlow values + setters), so every screen keeps working as before.
 *
 * [init] is called once from [app.auric.chat.AuricApp]; before that the
 * flows hold the defaults and setters apply optimistically in memory.
 */
object SettingsStore {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var dataStore: DataStore<Preferences>? = null

    private val themeKey = stringPreferencesKey("theme_mode")
    private val notificationsKey = booleanPreferencesKey("notifications_enabled")
    private val readReceiptsKey = booleanPreferencesKey("read_receipts_enabled")
    private val enterToSendKey = booleanPreferencesKey("enter_to_send")

    private val _themeMode = MutableStateFlow(ThemeMode.SYSTEM)
    val themeMode: StateFlow<ThemeMode> = _themeMode.asStateFlow()

    private val _notificationsEnabled = MutableStateFlow(true)
    val notificationsEnabled: StateFlow<Boolean> = _notificationsEnabled.asStateFlow()

    private val _readReceiptsEnabled = MutableStateFlow(true)
    val readReceiptsEnabled: StateFlow<Boolean> = _readReceiptsEnabled.asStateFlow()

    private val _enterToSend = MutableStateFlow(false)
    val enterToSend: StateFlow<Boolean> = _enterToSend.asStateFlow()

    fun init(context: Context) {
        if (dataStore != null) return
        val store = context.applicationContext.auricSettingsDataStore
        dataStore = store
        scope.launch {
            store.data
                .catch { emit(emptyPreferences()) }
                .collect { prefs ->
                    _themeMode.value =
                        runCatching { ThemeMode.valueOf(prefs[themeKey] ?: "SYSTEM") }
                            .getOrDefault(ThemeMode.SYSTEM)
                    _notificationsEnabled.value = prefs[notificationsKey] ?: true
                    _readReceiptsEnabled.value = prefs[readReceiptsKey] ?: true
                    _enterToSend.value = prefs[enterToSendKey] ?: false
                }
        }
    }

    fun setThemeMode(mode: ThemeMode) {
        _themeMode.value = mode
        scope.launch { dataStore?.edit { it[themeKey] = mode.name } }
    }

    fun setNotifications(enabled: Boolean) {
        _notificationsEnabled.value = enabled
        scope.launch { dataStore?.edit { it[notificationsKey] = enabled } }
    }

    fun setReadReceipts(enabled: Boolean) {
        _readReceiptsEnabled.value = enabled
        scope.launch { dataStore?.edit { it[readReceiptsKey] = enabled } }
    }

    fun setEnterToSend(enabled: Boolean) {
        _enterToSend.value = enabled
        scope.launch { dataStore?.edit { it[enterToSendKey] = enabled } }
    }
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
    fun createGroup(name: String, memberIds: List<String>): String =
        store.createGroup(name, memberIds)
    fun allContacts() = store.contacts.value
}
