package app.auric.chat.ui.screens

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Archive
import androidx.compose.material.icons.filled.Group
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import app.auric.chat.domain.model.ChatPreview
import app.auric.chat.presentation.ChatListViewModel
import app.auric.chat.ui.components.Avatar
import app.auric.chat.ui.components.ChatListItem
import app.auric.chat.ui.components.SearchField
import app.auric.chat.ui.motion.AuricMotion

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ChatListScreen(
    viewModel: ChatListViewModel,
    onChatClick: (String) -> Unit,
    onOpenSettings: () -> Unit,
    onOpenStarred: () -> Unit,
) {
    val previews by viewModel.previews.collectAsState()
    val query by viewModel.query.collectAsState()
    val showArchived by viewModel.showArchived.collectAsState()
    val archivedCount by viewModel.archivedCount.collectAsState()

    var menuExpanded by remember { mutableStateOf(false) }
    var longPressed by remember { mutableStateOf<ChatPreview?>(null) }
    var showNewChat by remember { mutableStateOf(false) }
    var showNewGroup by remember { mutableStateOf(false) }
    var showAbout by remember { mutableStateOf(false) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        "Auric",
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                },
                actions = {
                    IconButton(onClick = { menuExpanded = true }) {
                        Icon(Icons.Filled.MoreVert, contentDescription = "More options")
                    }
                    DropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
                        DropdownMenuItem(
                            text = { Text("New group") },
                            onClick = {
                                menuExpanded = false
                                showNewGroup = true
                            },
                            leadingIcon = { Icon(Icons.Filled.Group, contentDescription = null) },
                        )
                        DropdownMenuItem(
                            text = { Text("Starred messages") },
                            onClick = { menuExpanded = false; onOpenStarred() },
                            leadingIcon = { Icon(Icons.Filled.Star, contentDescription = null) },
                        )
                        DropdownMenuItem(
                            text = { Text("Settings") },
                            onClick = { menuExpanded = false; onOpenSettings() },
                        )
                        DropdownMenuItem(
                            text = { Text("About Auric") },
                            onClick = { menuExpanded = false; showAbout = true },
                        )
                    }
                },
            )
        },
        floatingActionButton = {
            FloatingActionButton(onClick = { showNewChat = true }) {
                Icon(Icons.Filled.Add, contentDescription = "New chat")
            }
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .padding(horizontal = 16.dp),
        ) {
            SearchField(query = query, onQueryChange = viewModel::onQueryChange)
            if (archivedCount > 0) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { viewModel.toggleShowArchived() }
                        .padding(vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Icon(Icons.Filled.Archive, contentDescription = null)
                    Text(
                        if (showArchived) "Archived chats — tap to hide" else "Archived",
                        style = MaterialTheme.typography.titleMedium,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        "$archivedCount",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            AnimatedContent(
                targetState = previews.isEmpty(),
                transitionSpec = {
                    AuricMotion.listContentEnter() togetherWith fadeOut(
                        animationSpec = AuricMotion.tweenFast(),
                    )
                },
                label = "chatListContent",
            ) { isEmpty ->
                if (isEmpty) {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text(
                            if (query.isBlank()) "No chats yet" else "No chats match \"$query\"",
                            style = MaterialTheme.typography.bodyLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                } else {
                    LazyColumn(modifier = Modifier.fillMaxSize()) {
                        items(previews, key = { it.chat.id }) { preview ->
                            ChatListItem(
                                preview = preview,
                                onClick = { onChatClick(preview.chat.id) },
                                onLongClick = { longPressed = preview },
                                modifier = Modifier.animateItem(),
                            )
                        }
                    }
                }
            }
        }
    }

    longPressed?.let { preview ->
        ChatActionsDialog(
            preview = preview,
            onDismiss = { longPressed = null },
            onPin = { viewModel.togglePin(preview.chat.id); longPressed = null },
            onArchive = { viewModel.toggleArchive(preview.chat.id); longPressed = null },
            onMute = { viewModel.toggleMute(preview.chat.id); longPressed = null },
            onMarkRead = {
                if (preview.chat.unreadCount > 0) viewModel.markRead(preview.chat.id)
                else viewModel.markUnread(preview.chat.id)
                longPressed = null
            },
            onDelete = { viewModel.deleteChat(preview.chat.id); longPressed = null },
        )
    }

    if (showNewChat) {
        NewChatDialog(
            contacts = viewModel.allContacts(),
            onDismiss = { showNewChat = false },
            onPick = { contactId ->
                showNewChat = false
                onChatClick(viewModel.ensureChat(contactId))
            },
            onNewGroup = {
                showNewChat = false
                showNewGroup = true
            },
        )
    }

    if (showNewGroup) {
        NewGroupDialog(
            contacts = viewModel.allContacts(),
            onDismiss = { showNewGroup = false },
            onCreate = { name, memberIds ->
                showNewGroup = false
                onChatClick(viewModel.createGroup(name, memberIds))
            },
        )
    }

    if (showAbout) {
        AlertDialog(
            onDismissRequest = { showAbout = false },
            title = { Text("About Auric") },
            text = {
                Text(
                    "Auric 0.2.0 — sample build.\n\n" +
                        "A modern messaging client UI. Chats, statuses and the call log " +
                        "run on fictional sample data on this device, now persisted " +
                        "locally with Room. Live WhatsApp sync via the Go backend " +
                        "is not connected yet.",
                )
            },
            confirmButton = {
                TextButton(onClick = { showAbout = false }) { Text("Close") }
            },
        )
    }
}

@Composable
private fun ChatActionsDialog(
    preview: ChatPreview,
    onDismiss: () -> Unit,
    onPin: () -> Unit,
    onArchive: () -> Unit,
    onMute: () -> Unit,
    onMarkRead: () -> Unit,
    onDelete: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(preview.contact.name) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                TextButton(onClick = onPin, modifier = Modifier.fillMaxWidth()) {
                    Text(if (preview.chat.isPinned) "Unpin chat" else "Pin chat", modifier = Modifier.fillMaxWidth())
                }
                TextButton(onClick = onArchive, modifier = Modifier.fillMaxWidth()) {
                    Text(if (preview.chat.isArchived) "Unarchive chat" else "Archive chat", modifier = Modifier.fillMaxWidth())
                }
                TextButton(onClick = onMute, modifier = Modifier.fillMaxWidth()) {
                    Text(if (preview.chat.isMuted) "Unmute notifications" else "Mute notifications", modifier = Modifier.fillMaxWidth())
                }
                TextButton(onClick = onMarkRead, modifier = Modifier.fillMaxWidth()) {
                    Text(if (preview.chat.unreadCount > 0) "Mark as read" else "Mark as unread", modifier = Modifier.fillMaxWidth())
                }
                TextButton(onClick = onDelete, modifier = Modifier.fillMaxWidth()) {
                    Text("Delete chat", color = MaterialTheme.colorScheme.error, modifier = Modifier.fillMaxWidth())
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        },
    )
}

/** Pick members, name the group, create it — the new group chat opens. */
@Composable
private fun NewGroupDialog(
    contacts: List<app.auric.chat.domain.model.Contact>,
    onDismiss: () -> Unit,
    onCreate: (String, List<String>) -> Unit,
) {
    var name by remember { mutableStateOf("") }
    var selected by remember { mutableStateOf(setOf<String>()) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("New group") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    placeholder = { Text("Group name") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    "Add members (${selected.size} selected)",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                LazyColumn {
                    items(contacts, key = { it.id }) { contact ->
                        val checked = contact.id in selected
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    selected = if (checked) selected - contact.id
                                    else selected + contact.id
                                }
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Checkbox(
                                checked = checked,
                                onCheckedChange = {
                                    selected = if (it) selected + contact.id
                                    else selected - contact.id
                                },
                            )
                            Avatar(contact = contact, size = 44.dp)
                            Text(contact.name, style = MaterialTheme.typography.titleMedium)
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(
                enabled = selected.isNotEmpty(),
                onClick = { onCreate(name, selected.toList()) },
            ) { Text("Create") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        },
    )
}

@Composable
private fun NewChatDialog(
    contacts: List<app.auric.chat.domain.model.Contact>,
    onDismiss: () -> Unit,
    onPick: (String) -> Unit,
    onNewGroup: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("New chat") },
        text = {
            LazyColumn {
                items(contacts, key = { it.id }) { contact ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { onPick(contact.id) }
                            .padding(vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Avatar(contact = contact, size = 44.dp)
                        Column {
                            Text(contact.name, style = MaterialTheme.typography.titleMedium)
                            Text(
                                contact.about,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        },
        dismissButton = {
            TextButton(onClick = onNewGroup) { Text("New group") }
        },
    )
}
