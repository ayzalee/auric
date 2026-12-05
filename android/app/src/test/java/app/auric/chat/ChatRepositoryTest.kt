package app.auric.chat

import app.auric.chat.data.InMemoryChatStore
import app.auric.chat.data.filterPreviews
import app.auric.chat.domain.model.MessageStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Unit tests for the in-memory store and the pure chat-list filter.
 * These run on the JVM with plain JUnit — no Android framework needed.
 */
class ChatRepositoryTest {

    private fun store() = InMemoryChatStore(now = 1_700_000_000_000L)

    @Test
    fun `seed data has chats, contacts and messages`() {
        val s = store()
        assertTrue(s.contacts.value.isNotEmpty())
        assertTrue(s.chats.value.isNotEmpty())
        assertTrue(s.chatPreviews().isNotEmpty())
        // Every chat resolves to a contact and has a message history entry.
        for (preview in s.chatPreviews()) {
            assertNotNull(preview.contact)
            assertTrue(s.messages(preview.chat.id).isNotEmpty())
        }
    }

    @Test
    fun `pinned chats sort first`() {
        val s = store()
        val previews = s.chatPreviews()
        val firstUnpinned = previews.indexOfFirst { !it.chat.isPinned }
        val lastPinned = previews.indexOfLast { it.chat.isPinned }
        assertTrue(lastPinned < firstUnpinned)
    }

    @Test
    fun `sendMessage appends and markChatRead clears unread`() {
        val s = store()
        val chatId = "chat-amara"
        val before = s.messages(chatId).size
        val sent = s.sendMessage(chatId, "Hello from the test")
        assertEquals(MessageStatus.SENDING, sent.status)
        assertEquals(before + 1, s.messages(chatId).size)
        assertEquals("Hello from the test", s.messages(chatId).last().body)

        s.markChatRead(chatId)
        assertEquals(0, s.chatById(chatId)?.unreadCount)
    }

    @Test
    fun `togglePin and toggleArchive flip state`() {
        val s = store()
        val chatId = "chat-priya"
        val wasPinned = s.chatById(chatId)?.isPinned ?: false
        s.togglePin(chatId)
        assertEquals(!wasPinned, s.chatById(chatId)?.isPinned)
        s.toggleArchive(chatId)
        assertTrue(s.chatById(chatId)?.isArchived ?: false)
    }

    @Test
    fun `deleteChat removes chat and messages`() {
        val s = store()
        s.deleteChat("chat-omar")
        assertEquals(null, s.chatById("chat-omar"))
        assertTrue(s.messages("chat-omar").isEmpty())
    }

    @Test
    fun `ensureChat reuses an existing chat and creates a new one`() {
        val s = store()
        assertEquals("chat-amara", s.ensureChat("c-amara"))
        val chatsBefore = s.chats.value.size
        val created = s.ensureChat("c-elena-new-contact")
        assertFalse(created == "chat-elena")
        assertEquals(chatsBefore + 1, s.chats.value.size)
    }

    @Test
    fun `filterPreviews matches contact name and message body`() {
        val s = store()
        val previews = s.chatPreviews()
        assertEquals(1, filterPreviews(previews, "amara").size)
        assertEquals("chat-amara", filterPreviews(previews, "amara")[0].chat.id)
        // "Next trip: the coastal path in October?" is Jonas's last message.
        assertEquals("chat-jonas", filterPreviews(previews, "coastal")[0].chat.id)
        assertEquals(previews.size, filterPreviews(previews, "  ").size)
        assertTrue(filterPreviews(previews, "zzzz-no-match").isEmpty())
    }

    @Test
    fun `receiveMessage increments unread`() {
        val s = store()
        val chatId = "chat-priya"
        val before = s.chatById(chatId)?.unreadCount ?: 0
        s.receiveMessage(chatId, "c-priya", "Ping!")
        assertEquals(before + 1, s.chatById(chatId)?.unreadCount)
    }
}
