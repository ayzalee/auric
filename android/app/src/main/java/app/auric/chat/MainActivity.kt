package app.auric.chat

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.ChatBubble
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Update
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavController
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import app.auric.chat.domain.model.ThemeMode
import app.auric.chat.navigation.AuricRoutes
import app.auric.chat.navigation.BottomDestination
import app.auric.chat.presentation.ChatDetailViewModel
import app.auric.chat.presentation.ChatListViewModel
import app.auric.chat.presentation.SettingsStore
import app.auric.chat.ui.motion.AuricMotion
import app.auric.chat.ui.screens.CallsScreen
import app.auric.chat.ui.screens.ChatDetailScreen
import app.auric.chat.ui.screens.ChatListScreen
import app.auric.chat.ui.screens.ProfileScreen
import app.auric.chat.ui.screens.SettingsScreen
import app.auric.chat.ui.screens.StarredMessagesScreen
import app.auric.chat.ui.screens.StatusViewerScreen
import app.auric.chat.ui.screens.UpdatesScreen
import app.auric.chat.ui.theme.AuricTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            val themeMode by SettingsStore.themeMode.collectAsState()
            val darkTheme = when (themeMode) {
                ThemeMode.SYSTEM -> isSystemInDarkTheme()
                ThemeMode.LIGHT -> false
                ThemeMode.DARK -> true
            }
            AuricTheme(darkTheme = darkTheme) {
                AuricApp()
            }
        }
    }
}

@Composable
private fun AuricApp() {
    val navController = rememberNavController()
    val navBackStackEntry by navController.currentBackStackEntryAsState()
    val currentRoute = navBackStackEntry?.destination?.route
    val bottomDestinations = BottomDestination.entries
    val showBottomNav = bottomDestinations.any { it.route == currentRoute }

    val chatListViewModel: ChatListViewModel = viewModel()
    val totalUnread by chatListViewModel.totalUnread.collectAsState()

    Scaffold(
        bottomBar = {
            if (showBottomNav) {
                AuricBottomNav(
                    currentRoute = currentRoute,
                    totalUnread = totalUnread,
                    onNavigate = { route -> navigateToBottom(navController, route) },
                )
            }
        },
    ) { padding ->
        NavHost(
            navController = navController,
            startDestination = AuricRoutes.CHATS,
            modifier = Modifier.padding(padding),
        ) {
            composable(AuricRoutes.CHATS) {
                ChatListScreen(
                    viewModel = chatListViewModel,
                    onChatClick = { chatId ->
                        navController.navigate(AuricRoutes.chatDetail(chatId))
                    },
                    onOpenSettings = { navigateToBottom(navController, AuricRoutes.SETTINGS) },
                    onOpenStarred = { navController.navigate(AuricRoutes.STARRED) },
                )
            }
            composable(
                route = AuricRoutes.CHAT_DETAIL,
                arguments = listOf(navArgument("chatId") { type = NavType.StringType }),
            ) { backStackEntry ->
                val chatId = backStackEntry.arguments?.getString("chatId") ?: return@composable
                val detailViewModel: ChatDetailViewModel = viewModel(
                    factory = viewModelFactory {
                        initializer { ChatDetailViewModel(chatId) }
                    },
                )
                ChatDetailScreen(
                    viewModel = detailViewModel,
                    onBack = { navController.popBackStack() },
                )
            }
            composable(AuricRoutes.UPDATES) {
                UpdatesScreen(
                    onStatusClick = { statusId ->
                        navController.navigate(AuricRoutes.statusViewer(statusId))
                    },
                )
            }
            composable(
                route = AuricRoutes.STATUS_VIEWER,
                arguments = listOf(navArgument("statusId") { type = NavType.StringType }),
            ) { backStackEntry ->
                val statusId = backStackEntry.arguments?.getString("statusId") ?: return@composable
                StatusViewerScreen(
                    statusId = statusId,
                    onDone = { navController.popBackStack() },
                )
            }
            composable(AuricRoutes.CALLS) {
                CallsScreen()
            }
            composable(AuricRoutes.SETTINGS) {
                SettingsScreen(
                    onOpenProfile = { navController.navigate(AuricRoutes.PROFILE) },
                )
            }
            composable(AuricRoutes.PROFILE) {
                ProfileScreen(onBack = { navController.popBackStack() })
            }
            composable(AuricRoutes.STARRED) {
                StarredMessagesScreen(
                    onBack = { navController.popBackStack() },
                    onChatClick = { chatId ->
                        navController.navigate(AuricRoutes.chatDetail(chatId))
                    },
                )
            }
        }
    }
}

private fun navigateToBottom(navController: NavController, route: String) {
    navController.navigate(route) {
        popUpTo(navController.graph.startDestinationId) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }
}

@Composable
private fun AuricBottomNav(
    currentRoute: String?,
    totalUnread: Int,
    onNavigate: (String) -> Unit,
) {
    NavigationBar {
        BottomDestination.entries.forEach { destination ->
            val selected = currentRoute == destination.route
            // The selected icon pops with a soft Auric spring; the
            // indicator keeps the gold secondary-container tint.
            val iconScale by animateFloatAsState(
                targetValue = if (selected) 1.18f else 1f,
                animationSpec = AuricMotion.springBouncy(),
                label = "navIconScale",
            )
            NavigationBarItem(
                selected = selected,
                onClick = { onNavigate(destination.route) },
                icon = {
                    val icon = when (destination) {
                        BottomDestination.CHATS -> Icons.Filled.ChatBubble
                        BottomDestination.UPDATES -> Icons.Filled.Update
                        BottomDestination.CALLS -> Icons.Filled.Call
                        BottomDestination.SETTINGS -> Icons.Filled.Settings
                    }
                    val scaledIcon = @Composable {
                        Icon(
                            icon,
                            contentDescription = destination.label,
                            modifier = Modifier.graphicsLayer(
                                scaleX = iconScale,
                                scaleY = iconScale,
                            ),
                        )
                    }
                    if (destination == BottomDestination.CHATS && totalUnread > 0) {
                        BadgedBox(badge = { Badge { Text(if (totalUnread > 99) "99+" else "$totalUnread") } }) {
                            scaledIcon()
                        }
                    } else {
                        scaledIcon()
                    }
                },
                label = { Text(destination.label) },
                colors = NavigationBarItemDefaults.colors(
                    indicatorColor = MaterialTheme.colorScheme.secondaryContainer,
                ),
            )
        }
    }
}
