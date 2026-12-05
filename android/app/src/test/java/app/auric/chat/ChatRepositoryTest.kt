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

    @Test
    fun `toggleReaction sets and clears a reaction`() {
        val s = store()
        s.toggleReaction("chat-amara", "m-a1", "❤️")
        assertEquals("❤️", s.messageById("chat-amara", "m-a1")?.reaction)
        s.toggleReaction("chat-amara", "m-a1", "❤️")
        assertEquals(null, s.messageById("chat-amara", "m-a1")?.reaction)
        s.toggleReaction("chat-amara", "m-a1", "👍")
        assertEquals("👍", s.messageById("chat-amara", "m-a1")?.reaction)
    }

    @Test
    fun `forwardMessage copies the message into the target chat`() {
        val s = store()
        val before = s.messages("chat-jonas").size
        val copy = s.forwardMessage("chat-amara", "m-a1", "chat-jonas")
        assertNotNull(copy)
        assertEquals("chat-jonas", copy?.chatId)
        assertTrue(copy?.isFromMe ?: false)
        assertEquals("Morning! Did you see the new Auric mockups?", copy?.body)
        assertEquals(before + 1, s.messages("chat-jonas").size)
        assertEquals(null, s.forwardMessage("chat-amara", "no-such-message", "chat-jonas"))
    }

    @Test
    fun `sendImageMessage and sendVoiceMessage carry media fields`() {
        val s = store()
        val image = s.sendImageMessage("chat-amara", "content://media/123")
        assertEquals(app.auric.chat.domain.model.MessageKind.IMAGE, image.kind)
        assertEquals("content://media/123", image.mediaUri)
        val voice = s.sendVoiceMessage("chat-amara", 7)
        assertEquals(app.auric.chat.domain.model.MessageKind.VOICE, voice.kind)
        assertEquals(7, voice.durationSeconds)
    }

    @Test
    fun `createGroup makes a group chat with its members named`() {
        val s = store()
        val chatId = s.createGroup("Trail Crew", listOf("c-jonas", "c-layla"))
        val chat = s.chatById(chatId)
        assertNotNull(chat)
        assertTrue(chat?.isGroup ?: false)
        assertEquals("Trail Crew", s.contactById(chat?.contactId ?: "")?.name)
        assertTrue(s.messages(chatId).isEmpty())
    }

    @Test
    fun `starredMessages lists starred across chats newest first`() {
        val s = store()
        assertTrue(s.starredMessages().isEmpty())
        s.toggleMessageStar("chat-amara", "m-a1")
        s.toggleMessageStar("chat-jonas", "m-j1")
        val starred = s.starredMessages()
        assertEquals(2, starred.size)
        // Jonas's message is newer than Amara's, so it sorts first.
        assertEquals("m-j1", starred[0].message.id)
        assertEquals("chat-jonas", starred[0].chat.id)
        assertEquals("Jonas Weber", starred[0].contact?.name)
    }

    @Test
    fun `restore replaces the whole store contents`() {
        val s = store()
        val contacts = s.contacts.value
        val chats = s.chats.value.filter { it.id == "chat-amara" }
        val messages = mapOf("chat-amara" to s.messages("chat-amara"))
        s.restore(contacts, chats, messages, s.statuses.value, s.calls.value, s.myProfile.value)
        assertEquals(1, s.chats.value.size)
        assertEquals("chat-amara", s.chats.value[0].id)
        assertEquals(6, s.messages("chat-amara").size)
        assertTrue(s.messages("chat-jonas").isEmpty())
    }
}
