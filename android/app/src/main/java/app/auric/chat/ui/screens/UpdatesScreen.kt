package app.auric.chat.ui.screens

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import app.auric.chat.data.avatarGradient
import app.auric.chat.domain.model.StatusUpdate
import app.auric.chat.presentation.UpdatesViewModel
import app.auric.chat.ui.components.Avatar
import app.auric.chat.ui.components.StatusRing
import app.auric.chat.ui.formatChatTime
import app.auric.chat.ui.motion.AuricMotion

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun UpdatesScreen(
    onStatusClick: (String) -> Unit,
    viewModel: UpdatesViewModel = viewModel(),
) {
    val recent by viewModel.recent.collectAsState()
    val viewed by viewModel.viewed.collectAsState()
    val myProfile by viewModel.myProfile.collectAsState()
    val myStatus = viewModel.myStatus()

    var showAddStatus by remember { mutableStateOf(false) }
    var newStatusText by remember { mutableStateOf("") }
    var followedChannels by remember { mutableStateOf(setOf<String>()) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        "Updates",
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                },
            )
        },
    ) { padding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            item {
                Text(
                    "Status",
                    style = MaterialTheme.typography.titleMedium,
                    modifier = Modifier.padding(start = 16.dp, top = 8.dp, bottom = 8.dp),
                )
            }
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { showAddStatus = true }
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box {
                        Avatar(
                            contact = app.auric.chat.domain.model.Contact(
                                id = "me",
                                name = myProfile.name,
                                about = myProfile.about,
                                hue = 45f,
                            ),
                            size = 56.dp,
                        )
                        Box(
                            modifier = Modifier
                                .align(Alignment.BottomEnd)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.primary)
                                .padding(2.dp),
                        ) {
                            Icon(
                                Icons.Filled.Add,
                                contentDescription = "Add status",
                                tint = MaterialTheme.colorScheme.onPrimary,
                                modifier = Modifier.width(16.dp).height(16.dp),
                            )
                        }
                    }
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text("My status", style = MaterialTheme.typography.titleMedium)
                        Text(
                            myStatus?.caption ?: "Tap to add a status update",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                        )
                    }
                }
            }
            if (recent.isNotEmpty()) {
                item {
                    Text(
                        "Recent updates",
                        style = MaterialTheme.typography.titleSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 16.dp, top = 12.dp, bottom = 4.dp),
                    )
                }
                items(recent, key = { it.first.id }) { (status, contact) ->
                    StatusRow(status = status, name = contact?.name ?: "Unknown", isViewed = false) {
                        onStatusClick(status.id)
                    }
                }
            }
            if (viewed.isNotEmpty()) {
                item {
                    Text(
                        "Viewed updates",
                        style = MaterialTheme.typography.titleSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 16.dp, top = 12.dp, bottom = 4.dp),
                    )
                }
                items(viewed, key = { it.first.id }) { (status, contact) ->
                    StatusRow(status = status, name = contact?.name ?: "Unknown", isViewed = true) {
                        onStatusClick(status.id)
                    }
                }
            }
            item {
                Text(
                    "Channels",
                    style = MaterialTheme.typography.titleMedium,
                    modifier = Modifier.padding(start = 16.dp, top = 20.dp, bottom = 8.dp),
                )
                Text(
                    "Sample channels. Following is local-only; real channels arrive " +
                        "with the backend integration.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
                )
            }
            items(listOf("Aurora Books" to "New releases every Friday", "Trail Mix Radio" to "Weekly hiking playlists")) { (name, desc) ->
                val followed = name in followedChannels
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Avatar(
                        contact = app.auric.chat.domain.model.Contact(
                            id = "ch-$name",
                            name = name,
                            about = desc,
                            hue = 200f,
                        ),
                        size = 48.dp,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(name, style = MaterialTheme.typography.titleMedium)
                        Text(desc, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Button(onClick = {
                        followedChannels = if (followed) followedChannels - name else followedChannels + name
                    }) {
                        Text(if (followed) "Following" else "Follow")
                    }
                }
            }
        }
    }

    if (showAddStatus) {
        AlertDialog(
            onDismissRequest = { showAddStatus = false },
            title = { Text("Add a status") },
            text = {
                OutlinedTextField(
                    value = newStatusText,
                    onValueChange = { newStatusText = it },
                    placeholder = { Text("What's on your mind?") },
                    singleLine = false,
                    maxLines = 3,
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        if (newStatusText.isNotBlank()) {
                            viewModel.addMyStatus(newStatusText.trim())
                        }
                        newStatusText = ""
                        showAddStatus = false
                    },
                ) { Text("Post") }
            },
            dismissButton = {
                TextButton(onClick = { showAddStatus = false }) { Text("Cancel") }
            },
        )
    }
}

@Composable
private fun StatusRow(
    status: StatusUpdate,
    name: String,
    isViewed: Boolean,
    onClick: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        StatusRing(
            contact = app.auric.chat.domain.model.Contact(
                id = status.contactId,
                name = name,
                about = "",
                hue = status.hue,
            ),
            isViewed = isViewed,
        )
        Spacer(Modifier.width(12.dp))
        Column {
            Text(name, style = MaterialTheme.typography.titleMedium)
            Text(
                formatChatTime(status.timestampMillis),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/**
 * Full-screen status viewer. Plays the tapped status, then advances through
 * the rest of that contact's statuses, one 5-second page each, with a
 * segmented progress bar. Each page is marked viewed as it finishes; tap
 * anywhere to dismiss early.
 */
@Composable
fun StatusViewerScreen(
    statusId: String,
    viewModel: UpdatesViewModel = viewModel(),
    onDone: () -> Unit,
) {
    val allStatuses by viewModel.allStatuses.collectAsState()

    // Queue: this contact's statuses from the tapped one onwards.
    val queue = remember(allStatuses, statusId) {
        val start = allStatuses.firstOrNull { it.id == statusId }
            ?: return@remember emptyList()
        val ordered = allStatuses
            .filter { it.contactId == start.contactId }
            .sortedBy { it.timestampMillis }
        ordered.drop(ordered.indexOfFirst { it.id == statusId })
    }
    var index by remember(statusId) { mutableIntStateOf(0) }
    val status = queue.getOrNull(index)
    val contact = status?.let { viewModel.contactById(it.contactId) }
    val (start, end) = avatarGradient(status?.hue ?: 170f)
    val progress = remember { Animatable(0f) }

    LaunchedEffect(status?.id) {
        if (status == null) {
            onDone()
            return@LaunchedEffect
        }
        progress.snapTo(0f)
        progress.animateTo(1f, animationSpec = tween(AuricMotion.STATUS_PAGE_MS))
        viewModel.markViewed(status.id)
        if (index >= queue.lastIndex) onDone() else index++
    }

    if (status == null) return

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Brush.linearGradient(listOf(start, end)))
            .clickable { onDone() },
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(20.dp),
            verticalArrangement = Arrangement.SpaceBetween,
        ) {
            Column {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if (contact != null) Avatar(contact = contact, size = 40.dp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(
                            contact?.name ?: "Status",
                            style = MaterialTheme.typography.titleMedium,
                            color = Color.White,
                            fontWeight = FontWeight.Bold,
                        )
                        Text(
                            formatChatTime(status.timestampMillis),
                            style = MaterialTheme.typography.bodySmall,
                            color = Color.White.copy(alpha = 0.85f),
                        )
                    }
                    IconButton(onClick = onDone) {
                        Icon(Icons.Filled.Close, contentDescription = "Close", tint = Color.White)
                    }
                }
                Spacer(Modifier.height(16.dp))
                // Segmented progress: one segment per status in the queue.
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    queue.forEachIndexed { i, _ ->
                        val fill = when {
                            i < index -> 1f
                            i == index -> progress.value
                            else -> 0f
                        }
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .height(4.dp)
                                .clip(CircleShape)
                                .background(Color.White.copy(alpha = 0.35f)),
                        ) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(fill)
                                    .height(4.dp)
                                    .clip(CircleShape)
                                    .background(Color.White),
                            )
                        }
                    }
                }
            }
            Text(
                status.caption,
                style = MaterialTheme.typography.headlineMedium,
                color = Color.White,
                fontWeight = FontWeight.Bold,
            )
            Text(
                "Sample status — real status media arrives with the backend integration.",
                style = MaterialTheme.typography.bodySmall,
                color = Color.White.copy(alpha = 0.8f),
            )
        }
    }
}
