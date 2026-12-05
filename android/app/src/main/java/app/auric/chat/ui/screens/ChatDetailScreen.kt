package app.auric.chat.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.EmojiEmotions
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.Send
import androidx.compose.material.icons.filled.VideoCall
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.auric.chat.domain.model.Message
import app.auric.chat.presentation.ChatDetailViewModel
import app.auric.chat.presentation.SettingsStore
import app.auric.chat.ui.components.Avatar
import app.auric.chat.ui.components.MessageBubble
import app.auric.chat.ui.theme.LocalAuricExtras
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ChatDetailScreen(
    viewModel: ChatDetailViewModel,
    onBack: () -> Unit,
) {
    val chat by viewModel.chat.collectAsState()
    val contact by viewModel.contact.collectAsState()
    val messages by viewModel.messages.collectAsState()
    val isTyping by viewModel.isTyping.collectAsState()
    val replyTo by viewModel.replyTo.collectAsState()
    val enterToSend by SettingsStore.enterToSend.collectAsState()

    var input by remember { mutableStateOf("") }
    var longPressed by remember { mutableStateOf<Message?>(null) }
    var showCallInfo by remember { mutableStateOf(false) }
    var showMediaInfo by remember { mutableStateOf(false) }

    val snackbarHostState = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboardManager.current
    val extras = LocalAuricExtras.current

    fun send() {
        if (input.isBlank()) return
        viewModel.sendMessage(input)
        input = ""
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.Filled.ArrowBack, contentDescription = "Back")
                    }
                },
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        contact?.let { Avatar(contact = it, size = 40.dp, showOnlineDot = true) }
                        Spacer(Modifier.width(10.dp))
                        Column {
                            Text(
                                contact?.name ?: "Chat",
                                style = MaterialTheme.typography.titleMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                when {
                                    isTyping -> "typing…"
                                    contact?.isOnline == true -> "Online"
                                    chat?.isGroup == true -> "Group · tap for info"
                                    else -> "Tap for info"
                                },
                                style = MaterialTheme.typography.bodySmall,
                                color = if (isTyping) MaterialTheme.colorScheme.primary
                                else MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                },
                actions = {
                    IconButton(onClick = { showCallInfo = true }) {
                        Icon(Icons.Filled.VideoCall, contentDescription = "Video call")
                    }
                    IconButton(onClick = { showCallInfo = true }) {
                        Icon(Icons.Filled.Call, contentDescription = "Voice call")
                    }
                },
            )
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .background(extras.chatBackground),
        ) {
            LazyColumn(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp),
                reverseLayout = true,
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                if (isTyping) {
                    item(key = "typing") {
                        TypingBubble()
                    }
                }
                items(messages.reversed(), key = { it.id }) { message ->
                    val displayName = if (chat?.isGroup == true && !message.isFromMe) {
                        viewModel.contactById(message.senderId)?.name
                    } else {
                        null
                    }
                    MessageBubble(
                        message = message,
                        senderName = displayName,
                        replyTo = message.replyToId?.let { viewModel.messageById(it) },
                        onLongClick = { longPressed = message },
                    )
                }
            }

            replyTo?.let { target ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(MaterialTheme.colorScheme.surfaceVariant)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(Modifier.weight(1f)) {
                        Text(
                            "Replying to ${if (target.isFromMe) "yourself" else (contact?.name ?: "message")}",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.primary,
                        )
                        Text(
                            target.body,
                            style = MaterialTheme.typography.bodySmall,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    IconButton(onClick = { viewModel.setReplyTo(null) }) {
                        Icon(Icons.Filled.Close, contentDescription = "Cancel reply")
                    }
                }
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 8.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(24.dp))
                        .background(MaterialTheme.colorScheme.surface),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    IconButton(onClick = {
                        scope.launch {
                            snackbarHostState.showSnackbar("Emoji picker is not available yet")
                        }
                    }) {
                        Icon(Icons.Filled.EmojiEmotions, contentDescription = "Emoji")
                    }
                    TextField(
                        value = input,
                        onValueChange = { input = it },
                        modifier = Modifier.weight(1f),
                        placeholder = { Text("Message") },
                        singleLine = false,
                        maxLines = 5,
                        keyboardOptions = KeyboardOptions(
                            imeAction = if (enterToSend) ImeAction.Send else ImeAction.Default,
                        ),
                        keyboardActions = KeyboardActions(onSend = { send() }),
                        colors = TextFieldDefaults.colors(
                            focusedContainerColor = Color.Transparent,
                            unfocusedContainerColor = Color.Transparent,
                            focusedIndicatorColor = Color.Transparent,
                            unfocusedIndicatorColor = Color.Transparent,
                        ),
                    )
                    IconButton(onClick = { showMediaInfo = true }) {
                        Icon(Icons.Filled.Add, contentDescription = "Attach media")
                    }
                }
                Spacer(Modifier.width(8.dp))
                if (input.isBlank()) {
                    IconButton(
                        onClick = {
                            scope.launch {
                                snackbarHostState.showSnackbar("Voice messages are not available yet")
                            }
                        },
                        modifier = Modifier
                            .size(48.dp)
                            .clip(CircleShape)
                            .background(MaterialTheme.colorScheme.primary),
                    ) {
                        Icon(
                            Icons.Filled.Mic,
                            contentDescription = "Record voice message",
                            tint = MaterialTheme.colorScheme.onPrimary,
                        )
                    }
                } else {
                    IconButton(
                        onClick = { send() },
                        modifier = Modifier
                            .size(48.dp)
                            .clip(CircleShape)
                            .background(MaterialTheme.colorScheme.primary),
                    ) {
                        Icon(
                            Icons.Filled.Send,
                            contentDescription = "Send",
                            tint = MaterialTheme.colorScheme.onPrimary,
                        )
                    }
                }
            }
        }
    }

    longPressed?.let { message ->
        AlertDialog(
            onDismissRequest = { longPressed = null },
            title = { Text("Message") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    TextButton(onClick = { viewModel.setReplyTo(message); longPressed = null }, modifier = Modifier.fillMaxWidth()) {
                        Text("Reply", modifier = Modifier.fillMaxWidth())
                    }
                    TextButton(onClick = { viewModel.toggleStar(message.id); longPressed = null }, modifier = Modifier.fillMaxWidth()) {
                        Text(if (message.isStarred) "Unstar" else "Star", modifier = Modifier.fillMaxWidth())
                    }
                    TextButton(
                        onClick = {
                            clipboard.setText(AnnotatedString(message.body))
                            longPressed = null
                            scope.launch { snackbarHostState.showSnackbar("Copied") }
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text("Copy", modifier = Modifier.fillMaxWidth())
                    }
                    TextButton(onClick = { viewModel.deleteMessage(message.id); longPressed = null }, modifier = Modifier.fillMaxWidth()) {
                        Text("Delete", color = MaterialTheme.colorScheme.error, modifier = Modifier.fillMaxWidth())
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { longPressed = null }) { Text("Cancel") }
            },
        )
    }

    if (showCallInfo) {
        NotImplementedDialog(
            title = "Calls aren't connected yet",
            text = "Voice and video calls need the live WhatsApp connection from the " +
                "Go backend. This build only shows the simulated call log.",
            onDismiss = { showCallInfo = false },
        )
    }
    if (showMediaInfo) {
        NotImplementedDialog(
            title = "Media messages aren't available yet",
            text = "Sending photos, videos and files needs the backend media upload " +
                "path. Text messages work locally in this build.",
            onDismiss = { showMediaInfo = false },
        )
    }
}

@Composable
private fun TypingBubble() {
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Start) {
        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(16.dp))
                .background(LocalAuricExtras.current.incomingBubble)
                .padding(horizontal = 16.dp, vertical = 12.dp),
        ) {
            Text(
                "typing…",
                style = MaterialTheme.typography.bodyLarge,
                fontStyle = androidx.compose.ui.text.font.FontStyle.Italic,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
fun NotImplementedDialog(title: String, text: String, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = { Text(text) },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text("OK") }
        },
    )
}
