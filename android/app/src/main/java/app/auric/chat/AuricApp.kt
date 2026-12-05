package app.auric.chat

import android.app.Application
import app.auric.chat.data.ChatRepository
import app.auric.chat.data.SampleData
import app.auric.chat.data.local.AuricDao
import app.auric.chat.data.local.AuricDatabase
import app.auric.chat.data.local.toCall
import app.auric.chat.data.local.toChat
import app.auric.chat.data.local.toContact
import app.auric.chat.data.local.toEntity
import app.auric.chat.data.local.toMessage
import app.auric.chat.data.local.toProfile
import app.auric.chat.data.local.toStatus
import app.auric.chat.presentation.SettingsStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.launch

/**
 * Application entry point. On start it initialises persisted settings and
 * wires Room persistence into the in-memory store:
 *
 * - If Room already holds chats, the snapshot is restored into
 *   [ChatRepository.store] (chats, messages, contacts, statuses, calls and
 *   profile survive a restart).
 * - On first run Room is seeded from the sample store, so there is always
 *   something to restore next time.
 * - Afterwards every change to the store is saved back to Room, debounced
 *   by 800 ms so a burst of sends/typing updates becomes a single write.
 */
class AuricApp : Application() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val store get() = ChatRepository.store

    override fun onCreate() {
        super.onCreate()
        SettingsStore.init(this)
        val database = AuricDatabase.create(this)
        scope.launch {
            val dao = database.dao
            if (dao.getAllChats().isNotEmpty()) {
                restoreSnapshot(dao)
            } else {
                saveSnapshot(dao)
            }
            combine(
                store.contacts,
                store.chats,
                store.messagesByChat,
                store.statuses,
                store.calls,
                store.myProfile,
            ) { _, _, _, _, _, _ -> Unit }
                .debounce(800)
                .collect { saveSnapshot(dao) }
        }
    }

    private suspend fun restoreSnapshot(dao: AuricDao) {
        val messagesByChat = dao.getAllMessages()
            .map { it.toMessage() }
            .groupBy { it.chatId }
        val profile = dao.getProfile()?.toProfile() ?: SampleData.me
        store.restore(
            contacts = dao.getAllContacts().map { it.toContact() },
            chats = dao.getAllChats().map { it.toChat() },
            messagesByChat = messagesByChat,
            statuses = dao.getAllStatuses().map { it.toStatus() },
            calls = dao.getAllCalls().map { it.toCall() },
            profile = profile,
        )
    }

    private suspend fun saveSnapshot(dao: AuricDao) {
        dao.replaceAll(
            contacts = store.contacts.value.map { it.toEntity() },
            chats = store.chats.value.map { it.toEntity() },
            messages = store.messagesByChat.value.values.flatten().map { it.toEntity() },
            statuses = store.statuses.value.map { it.toEntity() },
            calls = store.calls.value.map { it.toEntity() },
            profile = store.myProfile.value.toEntity(),
        )
    }
}
