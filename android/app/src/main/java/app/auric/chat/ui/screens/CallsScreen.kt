package app.auric.chat.ui.screens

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
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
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
import androidx.lifecycle.viewmodel.compose.viewModel
import app.auric.chat.domain.model.Contact
import app.auric.chat.presentation.CallFilter
import app.auric.chat.presentation.CallsViewModel
import app.auric.chat.ui.components.Avatar
import app.auric.chat.ui.components.CallListItem

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CallsScreen(viewModel: CallsViewModel = viewModel()) {
    val calls by viewModel.calls.collectAsState()
    val filter by viewModel.filter.collectAsState()
    var showNewCall by remember { mutableStateOf(false) }
    var showCallInfo by remember { mutableStateOf(false) }
    var pickedContact by remember { mutableStateOf<Contact?>(null) }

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
                            onCallClick = { pickedContact = contact; showCallInfo = true },
                            onVideoClick = { pickedContact = contact; showCallInfo = true },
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

    if (showCallInfo) {
        NotImplementedDialog(
            title = "Calls aren't connected yet",
            text = (pickedContact?.name?.let { "Calling $it isn't possible yet. " } ?: "") +
                "Voice and video calls need the live WhatsApp connection from the " +
                "Go backend. This call log is simulated sample data.",
            onDismiss = { showCallInfo = false; pickedContact = null },
        )
    }
}
