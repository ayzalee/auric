package app.auric.chat.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccessTime
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.CallMade
import androidx.compose.material.icons.filled.CallMissed
import androidx.compose.material.icons.filled.CallReceived
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.VideoCall
import androidx.compose.material.icons.filled.VolumeOff
import androidx.compose.material3.Badge
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.auric.chat.data.avatarGradient
import app.auric.chat.data.formatDuration
import app.auric.chat.data.initialsFor
import app.auric.chat.domain.model.CallDirection
import app.auric.chat.domain.model.CallLogEntry
import app.auric.chat.domain.model.ChatPreview
import app.auric.chat.domain.model.Contact
import app.auric.chat.domain.model.Message
import app.auric.chat.domain.model.MessageKind
import app.auric.chat.domain.model.MessageStatus
import app.auric.chat.ui.formatChatTime
import app.auric.chat.ui.formatMessageTime
import app.auric.chat.ui.theme.LocalAuricExtras

// ---------------------------------------------------------------------------
// Avatar
// ---------------------------------------------------------------------------

/** Initials on an original two-colour gradient. No photos are bundled. */
@Composable
fun Avatar(
    contact: Contact,
    size: Dp = 52.dp,
    showOnlineDot: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val (start, end) = avatarGradient(contact.hue)
    Box(modifier = modifier.size(size)) {
        Box(
            modifier = Modifier
                .matchParentSize()
                .clip(CircleShape)
                .background(Brush.linearGradient(listOf(start, end))),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = initialsFor(contact.name),
                color = Color.White,
                fontWeight = FontWeight.Bold,
                fontSize = (size.value * 0.38f).sp,
            )
        }
        if (showOnlineDot && contact.isOnline) {
            OnlineDot(modifier = Modifier.align(Alignment.BottomEnd))
        }
    }
}

@Composable
fun OnlineDot(modifier: Modifier = Modifier) {
    Box(
        modifier = modifier
            .size(14.dp)
            .clip(CircleShape)
            .background(Color(0xFF22C55E))
            .border(2.dp, MaterialTheme.colorScheme.surface, CircleShape),
    )
}

// ---------------------------------------------------------------------------
// Unread badge
// ---------------------------------------------------------------------------

@Composable
fun UnreadBadge(count: Int, modifier: Modifier = Modifier) {
    if (count <= 0) return
    Badge(
        modifier = modifier,
        containerColor = MaterialTheme.colorScheme.primary,
        contentColor = MaterialTheme.colorScheme.onPrimary,
    ) {
        Text(text = if (count > 99) "99+" else count.toString())
    }
}

// ---------------------------------------------------------------------------
// Search field
// ---------------------------------------------------------------------------

@Composable
fun SearchField(
    query: String,
    onQueryChange: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    OutlinedTextField(
        value = query,
        onValueChange = onQueryChange,
        modifier = modifier.fillMaxWidth(),
        placeholder = { Text("Search chats and contacts") },
        leadingIcon = { Icon(Icons.Filled.Search, contentDescription = "Search") },
        trailingIcon = {
            if (query.isNotEmpty()) {
                IconButton(onClick = { onQueryChange("") }) {
                    Icon(Icons.Filled.Clear, contentDescription = "Clear search")
                }
            }
        },
        singleLine = true,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        shape = RoundedCornerShape(24.dp),
        colors = OutlinedTextFieldDefaults.colors(
            focusedContainerColor = MaterialTheme.colorScheme.surfaceVariant,
            unfocusedContainerColor = MaterialTheme.colorScheme.surfaceVariant,
            focusedBorderColor = Color.Transparent,
            unfocusedBorderColor = Color.Transparent,
        ),
    )
}

// ---------------------------------------------------------------------------
// Chat list item
// ---------------------------------------------------------------------------

@Composable
fun ChatListItem(
    preview: ChatPreview,
    onClick: () -> Unit,
    onLongClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val chat = preview.chat
    val contact = preview.contact
    val last = preview.lastMessage
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clickable(onClick = onClick, onLongClick = onLongClick)
            .padding(horizontal = 16.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Avatar(contact = contact, showOnlineDot = true)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = contact.name,
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (last != null) {
                    Text(
                        text = formatChatTime(last.timestampMillis),
                        style = MaterialTheme.typography.labelSmall,
                        color = if (chat.unreadCount > 0 && !chat.isMuted) {
                            MaterialTheme.colorScheme.primary
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                    )
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (chat.isPinned) {
                    Icon(
                        Icons.Filled.PushPin,
                        contentDescription = "Pinned",
                        modifier = Modifier.size(14.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.width(4.dp))
                }
                if (chat.isMuted) {
                    Icon(
                        Icons.Filled.VolumeOff,
                        contentDescription = "Muted",
                        modifier = Modifier.size(14.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.width(4.dp))
                }
                if (preview.isTyping) {
                    Text(
                        text = "typing…",
                        style = MaterialTheme.typography.bodyMedium,
                        fontStyle = FontStyle.Italic,
                        color = MaterialTheme.colorScheme.primary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                } else {
                    Text(
                        text = last?.let { lastMessagePreview(it) } ?: contact.about,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                }
                if (chat.unreadCount > 0) {
                    Spacer(Modifier.width(8.dp))
                    UnreadBadge(chat.unreadCount)
                }
            }
        }
    }
}

private fun lastMessagePreview(message: Message): String {
    val prefix = if (message.isFromMe) "You: " else ""
    return when (message.kind) {
        MessageKind.TEXT -> prefix + message.body
        MessageKind.IMAGE -> prefix + "📷 Photo"
        MessageKind.AUDIO -> prefix + "🎙 Voice message"
    }
}

// ---------------------------------------------------------------------------
// Status ring
// ---------------------------------------------------------------------------

@Composable
fun StatusRing(
    contact: Contact,
    isViewed: Boolean,
    size: Dp = 56.dp,
    modifier: Modifier = Modifier,
) {
    val (start, end) = avatarGradient(contact.hue)
    val ringBrush = if (isViewed) {
        Brush.linearGradient(
            listOf(
                MaterialTheme.colorScheme.outline,
                MaterialTheme.colorScheme.outline,
            ),
        )
    } else {
        Brush.linearGradient(listOf(start, end, LocalAuricExtras.current.goldAccent))
    }
    Box(
        modifier = modifier
            .size(size)
            .clip(CircleShape)
            .border(3.dp, ringBrush, CircleShape)
            .padding(3.dp),
        contentAlignment = Alignment.Center,
    ) {
        Avatar(contact = contact, size = size - 12.dp)
    }
}

// ---------------------------------------------------------------------------
// Settings row
// ---------------------------------------------------------------------------

@Composable
fun SettingsRow(
    title: String,
    subtitle: String? = null,
    icon: ImageVector,
    onClick: (() -> Unit)? = null,
    trailing: @Composable (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .let { m -> if (onClick != null) m.clickable(onClick = onClick) else m }
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(40.dp)
                .clip(CircleShape)
                .background(MaterialTheme.colorScheme.primaryContainer),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                icon,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onPrimaryContainer,
                modifier = Modifier.size(22.dp),
            )
        }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            if (subtitle != null) {
                Text(
                    subtitle,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (trailing != null) {
            trailing()
        } else if (onClick != null) {
            Icon(
                Icons.Filled.ChevronRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

// ---------------------------------------------------------------------------
// Call list item
// ---------------------------------------------------------------------------

@Composable
fun CallListItem(
    entry: CallLogEntry,
    contact: Contact,
    onCallClick: () -> Unit,
    onVideoClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val directionIcon = when (entry.direction) {
        CallDirection.INCOMING -> Icons.Filled.CallReceived
        CallDirection.OUTGOING -> Icons.Filled.CallMade
        CallDirection.MISSED -> Icons.Filled.CallMissed
    }
    val directionColor = if (entry.direction == CallDirection.MISSED) {
        MaterialTheme.colorScheme.error
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Avatar(contact = contact)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                contact.name,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    directionIcon,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp),
                    tint = directionColor,
                )
                Spacer(Modifier.width(4.dp))
                Text(
                    text = formatChatTime(entry.timestampMillis) +
                        " · " + formatDuration(entry.durationSeconds),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        IconButton(onClick = onCallClick) {
            Icon(Icons.Filled.Call, contentDescription = "Call ${contact.name}")
        }
        IconButton(onClick = onVideoClick) {
            Icon(Icons.Filled.VideoCall, contentDescription = "Video call ${contact.name}")
        }
    }
}

// ---------------------------------------------------------------------------
// Message bubble
// ---------------------------------------------------------------------------

@Composable
fun MessageBubble(
    message: Message,
    senderName: String?,
    replyTo: Message?,
    onLongClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val extras = LocalAuricExtras.current
    val isMine = message.isFromMe
    val bubbleColor = if (isMine) extras.outgoingBubble else extras.incomingBubble
    val shape = if (isMine) {
        RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp, bottomStart = 16.dp, bottomEnd = 4.dp)
    } else {
        RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp, bottomStart = 4.dp, bottomEnd = 16.dp)
    }
    Row(
        modifier = modifier.fillMaxWidth(),
        horizontalArrangement = if (isMine) Arrangement.End else Arrangement.Start,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth(0.78f)
                .clip(shape)
                .background(bubbleColor)
                .clickable(onClick = {}, onLongClick = onLongClick)
                .padding(horizontal = 12.dp, vertical = 8.dp),
        ) {
            if (senderName != null && !isMine) {
                Text(
                    senderName,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.primary,
                )
            }
            if (replyTo != null) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f))
                        .padding(horizontal = 8.dp, vertical = 6.dp),
                ) {
                    Text(
                        text = if (replyTo.isFromMe) "You" else "Reply",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                    Text(
                        text = replyTo.body,
                        style = MaterialTheme.typography.bodySmall,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Spacer(Modifier.size(4.dp))
            }
            when (message.kind) {
                MessageKind.TEXT -> Text(
                    message.body,
                    style = MaterialTheme.typography.bodyLarge,
                )
                MessageKind.IMAGE -> Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Filled.Image, contentDescription = null)
                    Spacer(Modifier.width(8.dp))
                    Text("Photo — media preview not yet available", style = MaterialTheme.typography.bodyMedium)
                }
                MessageKind.AUDIO -> Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Filled.PlayArrow, contentDescription = null)
                    Spacer(Modifier.width(8.dp))
                    Text("Voice message — playback not yet available", style = MaterialTheme.typography.bodyMedium)
                }
            }
            Row(
                modifier = Modifier.align(Alignment.End),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (message.isStarred) {
                    Text("★ ", style = MaterialTheme.typography.labelSmall)
                }
                Text(
                    formatMessageTime(message.timestampMillis),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (isMine) {
                    Spacer(Modifier.width(4.dp))
                    when (message.status) {
                        MessageStatus.SENDING -> Icon(
                            Icons.Filled.AccessTime,
                            contentDescription = "Sending",
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        MessageStatus.SENT -> Icon(
                            Icons.Filled.Check,
                            contentDescription = "Sent",
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        MessageStatus.DELIVERED -> Icon(
                            Icons.Filled.DoneAll,
                            contentDescription = "Delivered",
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        MessageStatus.READ -> Icon(
                            Icons.Filled.DoneAll,
                            contentDescription = "Read",
                            modifier = Modifier.size(15.dp),
                            tint = MaterialTheme.colorScheme.primary,
                        )
                    }
                }
            }
        }
    }
}
