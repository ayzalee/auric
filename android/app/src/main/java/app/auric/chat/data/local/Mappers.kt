package app.auric.chat.data.local

import app.auric.chat.domain.model.CallDirection
import app.auric.chat.domain.model.CallLogEntry
import app.auric.chat.domain.model.Chat
import app.auric.chat.domain.model.Contact
import app.auric.chat.domain.model.Message
import app.auric.chat.domain.model.MessageKind
import app.auric.chat.domain.model.MessageStatus
import app.auric.chat.domain.model.MyProfile
import app.auric.chat.domain.model.StatusUpdate

// ---------------------------------------------------------------------------
// Contacts
// ---------------------------------------------------------------------------

fun Contact.toEntity() = ContactEntity(id, name, about, isOnline, isBusiness, hue)
fun ContactEntity.toContact() = Contact(id, name, about, isOnline, isBusiness, hue)

// ---------------------------------------------------------------------------
// Chats
// ---------------------------------------------------------------------------

fun Chat.toEntity() = ChatEntity(id, contactId, isGroup, isPinned, isArchived, isMuted, unreadCount)
fun ChatEntity.toChat() = Chat(id, contactId, isGroup, isPinned, isArchived, isMuted, unreadCount)

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

fun Message.toEntity() = MessageEntity(
    id = id,
    chatId = chatId,
    senderId = senderId,
    isFromMe = isFromMe,
    body = body,
    timestampMillis = timestampMillis,
    status = status.name,
    kind = kind.name,
    replyToId = replyToId,
    isStarred = isStarred,
    reaction = reaction,
    mediaUri = mediaUri,
    durationSeconds = durationSeconds,
)

fun MessageEntity.toMessage() = Message(
    id = id,
    chatId = chatId,
    senderId = senderId,
    isFromMe = isFromMe,
    body = body,
    timestampMillis = timestampMillis,
    status = runCatching { MessageStatus.valueOf(status) }.getOrDefault(MessageStatus.SENT),
    kind = runCatching { MessageKind.valueOf(kind) }.getOrDefault(MessageKind.TEXT),
    replyToId = replyToId,
    isStarred = isStarred,
    reaction = reaction,
    mediaUri = mediaUri,
    durationSeconds = durationSeconds,
)

// ---------------------------------------------------------------------------
// Statuses
// ---------------------------------------------------------------------------

fun StatusUpdate.toEntity() =
    StatusEntity(id, contactId, caption, timestampMillis, isViewed, hue)

fun StatusEntity.toStatus() =
    StatusUpdate(id, contactId, caption, timestampMillis, isViewed, hue)

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

fun CallLogEntry.toEntity() =
    CallEntity(id, contactId, direction.name, isVideo, timestampMillis, durationSeconds)

fun CallEntity.toCall() = CallLogEntry(
    id = id,
    contactId = contactId,
    direction = runCatching { CallDirection.valueOf(direction) }.getOrDefault(CallDirection.INCOMING),
    isVideo = isVideo,
    timestampMillis = timestampMillis,
    durationSeconds = durationSeconds,
)

// ---------------------------------------------------------------------------
// Profile
// ---------------------------------------------------------------------------

fun MyProfile.toEntity() = ProfileEntity(name = name, about = about, phone = phone)
fun ProfileEntity.toProfile() = MyProfile(name, about, phone)
