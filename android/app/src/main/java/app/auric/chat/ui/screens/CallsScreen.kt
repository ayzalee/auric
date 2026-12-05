package app.auric.chat.ui.screens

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
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.VolumeOff
import androidx.compose.material.icons.filled.VolumeUp
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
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
import app.auric.chat.data.formatDuration
import app.auric.chat.domain.model.Contact
import app.auric.chat.presentation.CallFilter
import app.auric.chat.presentation.CallsViewModel
import app.auric.chat.ui.components.Avatar
import app.auric.chat.ui.components.CallListItem
import kotlinx.coroutines.delay

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CallsScreen(viewModel: CallsViewModel = viewModel()) {
    val calls by viewModel.calls.collectAsState()
    val filter by viewModel.filter.collectAsState()
    var showNewCall by remember { mutableStateOf(false) }
    var activeCall by remember { mutableStateOf<ActiveCall?>(null) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        "Calls",
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                },
            )
        },
        floatingActionButton = {
            FloatingActionButton(onClick = { showNewCall = true }) {
                Icon(Icons.Filled.Add, contentDescription = "New call")
            }
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                FilterChip(
                    selected = filter == CallFilter.ALL,
                    onClick = { viewModel.setFilter(CallFilter.ALL) },
                    label = { Text("All") },
                )
                FilterChip(
                    selected = filter == CallFilter.MISSED,
                    onClick = { viewModel.setFilter(CallFilter.MISSED) },
                    label = { Text("Missed") },
                )
            }
            if (calls.isEmpty()) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    Text(
                        "No missed calls",
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            } else {
                LazyColumn(modifier = Modifier.fillMaxSize()) {
                    items(calls, key = { it.first.id }) { (entry, contact) ->
                        CallListItem(
                            entry = entry,
                            contact = contact ?: Contact(entry.contactId, "Unknown", ""),
                            onCallClick = { activeCall = ActiveCall(contact, isVideo = false) },
                            onVideoClick = { activeCall = ActiveCall(contact, isVideo = true) },
                        )
                    }
                }
            }
        }
    }

    if (showNewCall) {
        AlertDialog(
            onDismissRequest = { showNewCall = false },
            title = { Text("New call") },
            text = {
                LazyColumn {
                    items(viewModel.allContacts(), key = { it.id }) { contact ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    showNewCall = false
                                    activeCall = ActiveCall(contact, isVideo = false)
                                }
                                .padding(vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Avatar(contact = contact, size = 44.dp)
                            Text(contact.name, style = MaterialTheme.typography.titleMedium)
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showNewCall = false }) { Text("Close") }
            },
        )
    }

    activeCall?.let { call ->
        InCallOverlay(call = call, onEnd = { activeCall = null })
    }
}

/** A call in progress (simulated UI — no audio is transmitted yet). */
private data class ActiveCall(val contact: Contact?, val isVideo: Boolean)

/**
 * Full-screen in-call overlay: live timer, mute and speaker toggles, end
 * call. The timer is real; the audio path is not connected yet, which the
 * overlay says plainly.
 */
@Composable
private fun InCallOverlay(call: ActiveCall, onEnd: () -> Unit) {
    var seconds by remember { mutableIntStateOf(0) }
    var muted by remember { mutableStateOf(false) }
    var speaker by remember { mutableStateOf(false) }

    LaunchedEffect(call) {
        while (true) {
            delay(1_000)
            seconds++
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(
                Brush.verticalGradient(
                    listOf(Color(0xFF0B6B5E), Color(0xFF083F38), Color(0xFF121110)),
                ),
            ),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(12.dp),
            modifier = Modifier.padding(24.dp),
        ) {
            if (call.contact != null) {
                Avatar(contact = call.contact, size = 120.dp)
            }
            Text(
                call.contact?.name ?: "Unknown",
                style = MaterialTheme.typography.headlineMedium,
                fontWeight = FontWeight.Bold,
                color = Color.White,
            )
            Text(
                formatDuration(seconds),
                style = MaterialTheme.typography.titleLarge,
                color = Color.White.copy(alpha = 0.9f),
            )
            Text(
                (if (call.isVideo) "Video call" else "Voice call") +
                    " · simulated — no audio is transmitted yet",
                style = MaterialTheme.typography.bodyMedium,
                color = Color.White.copy(alpha = 0.7f),
            )
            Spacer(Modifier.height(24.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(24.dp)) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    IconButton(
                        onClick = { muted = !muted },
                        modifier = Modifier
                            .size(56.dp)
                            .clip(CircleShape)
                            .background(Color.White.copy(alpha = 0.16f)),
                    ) {
                        Icon(
                            if (muted) Icons.Filled.MicOff else Icons.Filled.Mic,
                            contentDescription = if (muted) "Unmute" else "Mute",
                            tint = Color.White,
                        )
                    }
                    Text(
                        if (muted) "Muted" else "Mute",
                        style = MaterialTheme.typography.labelMedium,
                        color = Color.White,
                    )
                }
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    IconButton(
                        onClick = { speaker = !speaker },
                        modifier = Modifier
                            .size(56.dp)
                            .clip(CircleShape)
                            .background(Color.White.copy(alpha = 0.16f)),
                    ) {
                        Icon(
                            if (speaker) Icons.Filled.VolumeUp else Icons.Filled.VolumeOff,
                            contentDescription = if (speaker) "Speaker on" else "Speaker off",
                            tint = Color.White,
                        )
                    }
                    Text(
                        "Speaker",
                        style = MaterialTheme.typography.labelMedium,
                        color = Color.White,
                    )
                }
            }
            Spacer(Modifier.height(16.dp))
            IconButton(
                onClick = onEnd,
                modifier = Modifier
                    .size(68.dp)
                    .clip(CircleShape)
                    .background(MaterialTheme.colorScheme.error),
            ) {
                Icon(
                    Icons.Filled.CallEnd,
                    contentDescription = "End call",
                    tint = Color.White,
                    modifier = Modifier.size(32.dp),
                )
            }
        }
    }
}
