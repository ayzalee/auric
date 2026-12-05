package app.auric.chat.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import app.auric.chat.data.ChatRepository
import app.auric.chat.data.SampleData
import app.auric.chat.data.StarredMessage
import app.auric.chat.domain.model.CallLogEntry
import app.auric.chat.domain.model.Contact
import app.auric.chat.domain.model.StatusUpdate
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn

class UpdatesViewModel : ViewModel() {
    private val store = ChatRepository.store

    /** All statuses, for the viewer queue. */
    val allStatuses: StateFlow<List<StatusUpdate>> = store.statuses

    /** Recent (unviewed) statuses with their contacts. */
    val recent: StateFlow<List<Pair<StatusUpdate, Contact?>>> =
        combine(store.statuses, store.contacts) { statuses, contacts ->
            statuses.filter { !it.isViewed }.map { it to contacts.firstOrNull { c -> c.id == it.contactId } }
        }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val viewed: StateFlow<List<Pair<StatusUpdate, Contact?>>> =
        combine(store.statuses, store.contacts) { statuses, contacts ->
            statuses.filter { it.isViewed }.map { it to contacts.firstOrNull { c -> c.id == it.contactId } }
        }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val myProfile = store.myProfile

    fun markViewed(statusId: String) = store.markStatusViewed(statusId)
    fun addMyStatus(caption: String) = store.addMyStatus(caption)
    fun statusById(id: String): StatusUpdate? = store.statuses.value.firstOrNull { it.id == id }
    fun contactById(id: String): Contact? = store.contactById(id)
    fun myStatus(): StatusUpdate? =
        store.statuses.value.firstOrNull { it.contactId == SampleData.ME_ID }
}

enum class CallFilter { ALL, MISSED }

class CallsViewModel : ViewModel() {
    private val store = ChatRepository.store

    private val _filter = kotlinx.coroutines.flow.MutableStateFlow(CallFilter.ALL)
    val filter: StateFlow<CallFilter> = _filter

    val calls: StateFlow<List<Pair<CallLogEntry, Contact?>>> =
        combine(store.calls, store.contacts, _filter) { calls, contacts, filter ->
            calls
                .filter { filter == CallFilter.ALL || it.direction == app.auric.chat.domain.model.CallDirection.MISSED }
                .map { it to contacts.firstOrNull { c -> c.id == it.contactId } }
        }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    fun setFilter(filter: CallFilter) { _filter.value = filter }
    fun allContacts(): List<Contact> = store.contacts.value
}

class SettingsViewModel : ViewModel() {
    val themeMode = SettingsStore.themeMode
    val notificationsEnabled = SettingsStore.notificationsEnabled
    val readReceiptsEnabled = SettingsStore.readReceiptsEnabled
    val enterToSend = SettingsStore.enterToSend
    val myProfile = ChatRepository.store.myProfile

    fun setThemeMode(mode: app.auric.chat.domain.model.ThemeMode) = SettingsStore.setThemeMode(mode)
    fun setNotifications(enabled: Boolean) = SettingsStore.setNotifications(enabled)
    fun setReadReceipts(enabled: Boolean) = SettingsStore.setReadReceipts(enabled)
    fun setEnterToSend(enabled: Boolean) = SettingsStore.setEnterToSend(enabled)
}

class ProfileViewModel : ViewModel() {
    private val store = ChatRepository.store
    val myProfile = store.myProfile

    fun save(name: String, about: String) = store.updateMyProfile(name, about)
}

/** Starred messages across all chats, newest first. */
class StarredViewModel : ViewModel() {
    private val store = ChatRepository.store

    val starred: StateFlow<List<StarredMessage>> =
        combine(store.chats, store.messagesByChat, store.contacts) { _, _, _ ->
            store.starredMessages()
        }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), store.starredMessages())
}
