package app.auric.chat.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material.icons.filled.DarkMode
import androidx.compose.material.icons.filled.Help
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Logout
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Palette
import androidx.compose.material.icons.filled.Security
import androidx.compose.material.icons.filled.Storage
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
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
import app.auric.chat.domain.model.ThemeMode
import app.auric.chat.presentation.SettingsViewModel
import app.auric.chat.ui.components.Avatar
import app.auric.chat.ui.components.SettingsRow
import app.auric.chat.domain.model.Contact

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    onOpenProfile: () -> Unit,
    viewModel: SettingsViewModel = viewModel(),
) {
    val themeMode by viewModel.themeMode.collectAsState()
    val notifications by viewModel.notificationsEnabled.collectAsState()
    val readReceipts by viewModel.readReceiptsEnabled.collectAsState()
    val enterToSend by viewModel.enterToSend.collectAsState()
    val profile by viewModel.myProfile.collectAsState()

    var showThemePicker by remember { mutableStateOf(false) }
    var infoDialog by remember { mutableStateOf<Pair<String, String>?>(null) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        "Settings",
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
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(onClick = onOpenProfile)
                        .padding(horizontal = 16.dp, vertical = 16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Avatar(
                        contact = Contact("me", profile.name, profile.about, hue = 45f),
                        size = 64.dp,
                    )
                    Spacer(Modifier.width(14.dp))
                    Column(Modifier.weight(1f)) {
                        Text(profile.name, style = MaterialTheme.typography.titleLarge)
                        Text(
                            profile.about,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
            item {
                SettingsRow(
                    title = "Account",
                    subtitle = "Security, number, privacy",
                    icon = Icons.Filled.AccountCircle,
                    onClick = {
                        infoDialog = "Account" to
                            "Account settings (phone number, two-step verification, " +
                            "delete account) arrive with the backend sign-in flow."
                    },
                )
                SettingsRow(
                    title = "Privacy",
                    subtitle = "Blocked contacts, last seen",
                    icon = Icons.Filled.Security,
                    onClick = {
                        infoDialog = "Privacy" to
                            "Privacy controls (last seen, profile photo, blocked contacts) " +
                            "arrive with the backend sign-in flow."
                    },
                )
                SettingsRow(
                    title = "Chats",
                    subtitle = "Theme, wallpaper, history",
                    icon = Icons.Filled.Palette,
                    onClick = { showThemePicker = true },
                )
                SettingsRow(
                    title = "Notifications",
                    subtitle = if (notifications) "On" else "Off",
                    icon = Icons.Filled.Notifications,
                    trailing = {
                        Switch(checked = notifications, onCheckedChange = viewModel::setNotifications)
                    },
                )
                SettingsRow(
                    title = "Read receipts",
                    subtitle = "Let contacts know when you've read their messages",
                    icon = Icons.Filled.Lock,
                    trailing = {
                        Switch(checked = readReceipts, onCheckedChange = viewModel::setReadReceipts)
                    },
                )
                SettingsRow(
                    title = "Enter sends message",
                    subtitle = "Send with the Enter key instead of a new line",
                    icon = Icons.Filled.DarkMode,
                    trailing = {
                        Switch(checked = enterToSend, onCheckedChange = viewModel::setEnterToSend)
                    },
                )
                SettingsRow(
                    title = "Storage and data",
                    subtitle = "Network usage, storage",
                    icon = Icons.Filled.Storage,
                    onClick = {
                        infoDialog = "Storage and data" to
                            "Storage management arrives with real media downloads and " +
                            "the backend connection."
                    },
                )
                SettingsRow(
                    title = "Help",
                    subtitle = "Help centre, contact us",
                    icon = Icons.Filled.Help,
                    onClick = {
                        infoDialog = "Help" to
                            "A help centre is not bundled in this sample build. " +
                            "See the project README for setup and roadmap notes."
                    },
                )
                SettingsRow(
                    title = "About Auric",
                    subtitle = "Version 0.2.0 · Sample build",
                    icon = Icons.Filled.Info,
                    onClick = {
                        infoDialog = "About Auric" to
                            "Auric 0.2.0 — sample build.\n\n" +
                            "Chats, statuses and the call log run on fictional sample " +
                            "data stored locally with Room. Live WhatsApp sync, real " +
                            "calls and media need the Go backend (see README)."
                    },
                )
                SettingsRow(
                    title = "Log out",
                    subtitle = "Sign out of Auric",
                    icon = Icons.Filled.Logout,
                    onClick = {
                        infoDialog = "Log out" to
                            "Sign-out isn't available yet — this build has no account " +
                            "session. It arrives with the backend sign-in flow."
                    },
                )
            }
        }
    }

    if (showThemePicker) {
        AlertDialog(
            onDismissRequest = { showThemePicker = false },
            title = { Text("Appearance") },
            text = {
                Column {
                    ThemeMode.entries.forEach { mode ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { viewModel.setThemeMode(mode); showThemePicker = false }
                                .padding(vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            RadioButton(
                                selected = themeMode == mode,
                                onClick = { viewModel.setThemeMode(mode); showThemePicker = false },
                            )
                            Text(
                                when (mode) {
                                    ThemeMode.SYSTEM -> "System default"
                                    ThemeMode.LIGHT -> "Light"
                                    ThemeMode.DARK -> "Dark"
                                },
                                style = MaterialTheme.typography.bodyLarge,
                            )
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showThemePicker = false }) { Text("Close") }
            },
        )
    }

    infoDialog?.let { (title, text) ->
        AlertDialog(
            onDismissRequest = { infoDialog = null },
            title = { Text(title) },
            text = { Text(text) },
            confirmButton = {
                TextButton(onClick = { infoDialog = null }) { Text("OK") }
            },
        )
    }
}
