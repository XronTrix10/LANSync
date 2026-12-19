package com.xrontrix.lansync.ui

import android.content.Context
import android.content.Intent
import android.widget.Toast
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.edit
import androidx.core.net.toUri
import androidx.navigation.compose.*
import bridge.Bridge
import com.xrontrix.lansync.R
import com.xrontrix.lansync.ui.screens.BrowseScreen
import com.xrontrix.lansync.ui.screens.DeviceIcon
import com.xrontrix.lansync.ui.screens.HomeScreen
import com.xrontrix.lansync.ui.screens.SettingsScreen
import com.xrontrix.lansync.ui.screens.formatSize
import com.xrontrix.lansync.ui.theme.*
import com.xrontrix.lansync.viewmodel.MainViewModel
import java.util.Locale

@Composable
fun MainScreen(
    viewModel: MainViewModel,
    onRefreshNetwork: () -> Unit,
    getRealPathFromURI: (String) -> String
) {
    val context = LocalContext.current
    val navController = rememberNavController()

    val req = viewModel.incomingRequest.value
    if (req != null) {
        Dialog(
            onDismissRequest = { },
            properties = DialogProperties(usePlatformDefaultWidth = false, dismissOnBackPress = false, dismissOnClickOutside = false)
        ) {
            Box(
                modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.5f)).padding(20.dp),
                contentAlignment = Alignment.Center
            ) {
                Surface(
                    shape = RoundedCornerShape(24.dp),
                    color = Panel,
                    border = BorderStroke(1.dp, Accent.copy(alpha = 0.3f)),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
                ) {
                    Column(
                        modifier = Modifier.padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Surface(
                            shape = CircleShape,
                            color = Accent.copy(alpha = 0.1f),
                            border = BorderStroke(1.dp, Accent.copy(alpha = 0.2f)),
                            modifier = Modifier.size(64.dp)
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(painter = painterResource(id = R.drawable.filled_security), contentDescription = null, tint = Accent, modifier = Modifier.size(28.dp))
                            }
                        }
                        Spacer(modifier = Modifier.height(16.dp))
                        Text("Connection Request", color = TextPrimary, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                        Spacer(modifier = Modifier.height(4.dp))
                        Text(
                            text = androidx.compose.ui.text.buildAnnotatedString {
                                withStyle(androidx.compose.ui.text.SpanStyle(fontWeight = FontWeight.Bold, color = TextPrimary)) { append(req.deviceName) }
                                append(" (${req.ip}) wants to connect.")
                            },
                            color = TextMuted, fontSize = 14.sp, textAlign = TextAlign.Center
                        )
                        Spacer(modifier = Modifier.height(24.dp))

                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            Surface(
                                onClick = { viewModel.rejectIncomingConnection() },
                                color = RedAccent.copy(alpha = 0.1f),
                                shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.weight(1f).height(45.dp)
                            ) {
                                Box(contentAlignment = Alignment.Center) { Text("Reject", color = RedAccent, fontWeight = FontWeight.SemiBold, fontSize = 14.sp) }
                            }

                            Surface(
                                onClick = { viewModel.acceptIncomingConnection() },
                                color = LightAccent.copy(alpha = 0.1f),
                                shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.weight(1f).height(45.dp)
                            ) {
                                Box(contentAlignment = Alignment.Center) { Text("Accept", color = LightAccent, fontWeight = FontWeight.SemiBold, fontSize = 14.sp) }
                            }
                        }
                    }
                }
            }
        }
    }

    val autoReq = viewModel.incomingAutoConnectRequest.value
    if (autoReq != null) {
        Dialog(
            onDismissRequest = { },
            properties = DialogProperties(usePlatformDefaultWidth = false, dismissOnBackPress = false, dismissOnClickOutside = false)
        ) {
            Box(
                modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.5f)).padding(20.dp),
                contentAlignment = Alignment.Center
            ) {
                Surface(
                    shape = RoundedCornerShape(24.dp), color = Panel, border = BorderStroke(1.dp, Accent.copy(alpha = 0.3f)),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
                ) {
                    Column(
                        modifier = Modifier.padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Surface(
                            shape = CircleShape, color = Color(0xFF10B981).copy(alpha = 0.1f), border = BorderStroke(1.dp, Color(0xFF10B981).copy(alpha = 0.2f)),
                            modifier = Modifier.size(64.dp)
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                // Assuming you use R.drawable.connect or a similar lightning/check icon
                                Icon(painter = painterResource(id = R.drawable.connect), contentDescription = null, tint = Color(0xFF10B981), modifier = Modifier.size(28.dp))
                            }
                        }
                        Spacer(modifier = Modifier.height(16.dp))
                        Text("Enable Auto-Connect?", color = TextPrimary, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                        Spacer(modifier = Modifier.height(4.dp))
                        Text(
                            text = androidx.compose.ui.text.buildAnnotatedString {
                                append("Would you like to automatically connect to ")
                                withStyle(androidx.compose.ui.text.SpanStyle(fontWeight = FontWeight.Bold, color = TextPrimary)) { append(autoReq.second) }
                                append(" whenever it is discovered?")
                            },
                            color = TextMuted, fontSize = 14.sp, textAlign = TextAlign.Center
                        )
                        Spacer(modifier = Modifier.height(24.dp))

                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            Surface(
                                onClick = { viewModel.resolveAutoConnect(false) },
                                color = Surface, shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.weight(1f).height(45.dp)
                            ) {
                                Box(contentAlignment = Alignment.Center) { Text("Not Now", color = TextMuted, fontWeight = FontWeight.SemiBold, fontSize = 14.sp) }
                            }

                            Surface(
                                onClick = { viewModel.resolveAutoConnect(true) },
                                color = Color(0xFF10B981).copy(alpha = 0.1f), shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.weight(1f).height(45.dp)
                            ) {
                                Box(contentAlignment = Alignment.Center) { Text("Enable", color = Color(0xFF10B981), fontWeight = FontWeight.SemiBold, fontSize = 14.sp) }
                            }
                        }
                    }
                }
            }
        }
    }

    val shareUris = viewModel.pendingShareUris.value
    val shareText = viewModel.pendingShareText.value
    if (shareUris.isNotEmpty() || !shareText.isNullOrBlank()) {
        val candidates = buildList {
            val addedIps = mutableSetOf<String>()
            viewModel.activeDeviceIP.value?.let { activeIp ->
                val recent = viewModel.recentDevicesState.value.find { it.ip == activeIp }
                add(Triple(activeIp, recent?.name ?: "Connected Device", viewModel.activeDeviceOS.value))
                addedIps.add(activeIp)
            }
            viewModel.discoveredDevices.value.forEach { d ->
                if (addedIps.add(d.ip)) {
                    add(Triple(d.ip, d.deviceName, d.os))
                }
            }
            viewModel.recentDevicesState.value.forEach { r ->
                if (addedIps.add(r.ip)) {
                    add(Triple(r.ip, r.name, r.os))
                }
            }
        }
        val subtitle = when {
            shareUris.size == 1 -> "Choose a device to send 1 file to:"
            shareUris.size > 1 -> "Choose a device to send ${shareUris.size} files to:"
            else -> "Choose a device to send shared text to:"
        }

        Dialog(
            onDismissRequest = { viewModel.dismissPendingShare() },
            properties = DialogProperties(usePlatformDefaultWidth = false)
        ) {
            Box(
                modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.5f)).padding(20.dp),
                contentAlignment = Alignment.Center
            ) {
                Surface(
                    shape = RoundedCornerShape(24.dp),
                    color = Panel,
                    border = BorderStroke(1.dp, Accent.copy(alpha = 0.3f)),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
                ) {
                    Column(modifier = Modifier.padding(20.dp)) {
                        Text("Send with LANSync", color = TextPrimary, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                        Spacer(modifier = Modifier.height(4.dp))
                        Text(subtitle, color = TextMuted, fontSize = 13.sp)
                        Spacer(modifier = Modifier.height(16.dp))

                        if (candidates.isEmpty()) {
                            Text(
                                "No devices found yet. Make sure LANSync is open on your other device.",
                                color = TextMuted,
                                fontSize = 13.sp,
                                textAlign = TextAlign.Center,
                                modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp)
                            )
                        } else {
                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                candidates.forEach { (ip, name, os) ->
                                    val isConnected = ip == viewModel.activeDeviceIP.value
                                    Surface(
                                        onClick = { viewModel.sendSharedItemsToDevice(ip) },
                                        shape = RoundedCornerShape(12.dp),
                                        color = if (isConnected) Accent.copy(alpha = 0.1f) else Surface,
                                        border = BorderStroke(1.dp, if (isConnected) Accent.copy(alpha = 0.4f) else Panel),
                                        modifier = Modifier.fillMaxWidth()
                                    ) {
                                        Row(
                                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            DeviceIcon(os, if (isConnected) Accent else TextMuted, Modifier.size(20.dp))
                                            Spacer(modifier = Modifier.width(12.dp))
                                            Column(modifier = Modifier.weight(1f)) {
                                                Text(name, color = TextPrimary, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                                                Text(
                                                    if (isConnected) "$ip • Connected" else ip,
                                                    color = if (isConnected) Accent else TextMuted,
                                                    fontSize = 11.sp
                                                )
                                            }
                                            Icon(
                                                painter = painterResource(id = R.drawable.upload_file),
                                                contentDescription = "Send",
                                                tint = Accent,
                                                modifier = Modifier.size(18.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        Spacer(modifier = Modifier.height(16.dp))
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                            TextButton(onClick = { viewModel.dismissPendingShare() }) {
                                Text("Cancel", color = TextMuted)
                            }
                        }
                    }
                }
            }
        }
    }

    Scaffold(
        bottomBar = {
            Column {
                val activeTransfers = viewModel.activeTransfers.value.values.toList()
                if (activeTransfers.isNotEmpty()) {
                    Surface(
                        color = Panel,
                        border = BorderStroke(1.dp, Accent.copy(alpha = 0.25f)),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            activeTransfers.forEach { transfer ->
                                val isUpload = transfer.direction == "upload"
                                val label = if (isUpload) "Sending" else "Receiving"
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Icon(
                                            painter = painterResource(
                                                id = if (isUpload) R.drawable.upload_file else R.drawable.download
                                            ),
                                            contentDescription = label,
                                            tint = Accent,
                                            modifier = Modifier.size(16.dp)
                                        )
                                        Spacer(modifier = Modifier.width(8.dp))
                                        Text(
                                            text = "$label ${transfer.filename}",
                                            color = TextPrimary,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                        Spacer(modifier = Modifier.width(8.dp))
                                        Text(
                                            text = if (transfer.total > 0) "${transfer.percent}%" else formatSize(transfer.transferred),
                                            color = Accent,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Bold
                                        )
                                    }
                                    if (transfer.total > 0) {
                                        LinearProgressIndicator(
                                            progress = { (transfer.percent.coerceIn(0, 100)) / 100f },
                                            modifier = Modifier.fillMaxWidth().height(3.dp),
                                            color = Accent,
                                            trackColor = Surface
                                        )
                                    } else {
                                        LinearProgressIndicator(
                                            modifier = Modifier.fillMaxWidth().height(3.dp),
                                            color = Accent,
                                            trackColor = Surface
                                        )
                                    }
                                    if (transfer.speedMBps > 0.0) {
                                        Text(
                                            text = String.format(Locale.US, "%.1f MB/s", transfer.speedMBps),
                                            color = TextMuted,
                                            fontSize = 10.sp
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                val navBackStackEntry by navController.currentBackStackEntryAsState()
                val currentRoute = navBackStackEntry?.destination?.route
                NavigationBar(containerColor = Surface, contentColor = TextMuted) {
                NavigationBarItem(
                    icon = {
                        Icon(
                            painter = painterResource(id = if (currentRoute == "home") R.drawable.home_filled else R.drawable.home_outlined),
                            contentDescription = "Home",
                            modifier = Modifier.size(24.dp)
                        )
                    },
                    label = { Text("Home") },
                    selected = currentRoute == "home",
                    onClick = { navController.navigate("home") },
                    colors = NavigationBarItemDefaults.colors(selectedIconColor = Accent, selectedTextColor = Accent, indicatorColor = Accent.copy(alpha = 0.15f), unselectedIconColor = TextMuted, unselectedTextColor = TextMuted)
                )

                NavigationBarItem(
                    icon = {
                        Icon(
                            painter = painterResource(id = if (currentRoute == "browse") R.drawable.folder_filled else R.drawable.folder_outlined),
                            contentDescription = "Browse",
                            modifier = Modifier.size(24.dp)
                        )
                    },
                    label = { Text("Browse") },
                    selected = currentRoute == "browse",
                    onClick = { navController.navigate("browse") },
                    colors = NavigationBarItemDefaults.colors(selectedIconColor = Accent, selectedTextColor = Accent, indicatorColor = Accent.copy(alpha = 0.15f), unselectedIconColor = TextMuted, unselectedTextColor = TextMuted)
                )

                NavigationBarItem(
                    icon = {
                        Icon(
                            painter = painterResource(id = if (currentRoute == "settings") R.drawable.settings_filled else R.drawable.settings_outlined),
                            contentDescription = "Settings",
                            modifier = Modifier.size(24.dp)
                        )
                    },
                    label = { Text("Settings") },
                    selected = currentRoute == "settings",
                    onClick = { navController.navigate("settings") },
                    colors = NavigationBarItemDefaults.colors(selectedIconColor = Accent, selectedTextColor = Accent, indicatorColor = Accent.copy(alpha = 0.15f), unselectedIconColor = TextMuted, unselectedTextColor = TextMuted)
                )
            }
            }
        },
        containerColor = BgBase
    ) { innerPadding ->
        NavHost(navController = navController, startDestination = "home", modifier = Modifier.padding(innerPadding)) {
            composable("home") {
                val sharedPrefs = context.getSharedPreferences("lansync_prefs", Context.MODE_PRIVATE)
                val savedName = sharedPrefs.getString("device_name", android.os.Build.MODEL) ?: android.os.Build.MODEL
                runCatching { Bridge.setDeviceName(savedName) }

                HomeScreen(
                    deviceName = savedName,
                    isNetworkAvailable = viewModel.isNetworkAvailable.value,
                    localIP = viewModel.currentLocalIP.value ?: "127.0.0.1",
                    connectedDevices = viewModel.connectedDevices.value,
                    activeDeviceIP = viewModel.activeDeviceIP.value,
                    recentDevices = viewModel.recentDevicesState.value,
                    discoveredDevices = viewModel.discoveredDevices.value,
                    isConnecting = viewModel.isConnecting.value,
                    clearIPInputTrigger = viewModel.clearIPInputTrigger.intValue,
                    onConnect = { ip -> viewModel.connectToDevice(ip) {} },
                    onSelectDevice = { ip -> viewModel.selectActiveDevice(ip) },
                    onDisconnect = { ip -> viewModel.disconnectFromDevice(ip) },
                    onRemoveRecentDevice = { ipToRemove ->
                        viewModel.removeRecentDevice(ipToRemove)
                    },
                    onRefreshNetwork = onRefreshNetwork,
                    onToggleAutoConnect = { ip, deviceId, enable ->
                        viewModel.toggleAutoConnect(ip, deviceId, enable)
                    }
                )
            }
            composable("browse") {
                LaunchedEffect(viewModel.activeDeviceIP.value) {
                    viewModel.activeDeviceIP.value?.let { ip -> viewModel.fetchRemoteFiles(ip, "/") }
                }

                val activeDeviceName = viewModel.connectedDevices.value.find { it.ip == viewModel.activeDeviceIP.value }?.name
                    ?: viewModel.recentDevicesState.value.find { it.ip == viewModel.activeDeviceIP.value }?.name
                    ?: "Connected Device"

                BrowseScreen(
                    activeDeviceIP = viewModel.activeDeviceIP.value,
                    activeDeviceOS = viewModel.activeDeviceOS.value,
                    activeDeviceName = activeDeviceName,
                    currentPath = viewModel.currentPath.value,
                    parentPath = viewModel.parentPath.value,
                    files = viewModel.remoteFiles.value,
                    isLoading = viewModel.isLoadingFiles.value,
                    onNavigate = { newPath -> viewModel.activeDeviceIP.value?.let { ip -> viewModel.fetchRemoteFiles(ip, newPath) } },
                    onShareClipboardClick = { viewModel.activeDeviceIP.value?.let { ip -> viewModel.shareMobileTextWithDesktop(ip) } },
                    onCreateFolder = { folderName ->
                        viewModel.activeDeviceIP.value?.let { ip -> viewModel.createRemoteFolder(ip, viewModel.currentPath.value, folderName) }
                    },
                    onUploadFiles = { uris ->
                        viewModel.activeDeviceIP.value?.let { ip ->
                            viewModel.uploadFiles(ip, viewModel.currentPath.value, uris)
                        }
                    },
                    onUploadFolder = { treeUri ->
                        viewModel.activeDeviceIP.value?.let { ip ->
                            viewModel.uploadFolder(ip, viewModel.currentPath.value, treeUri)
                        }
                    },
                    onDownloadFiles = { selectedFiles ->
                        viewModel.activeDeviceIP.value?.let { ip ->
                            viewModel.downloadFiles(ip, selectedFiles.toList())
                        }
                    },
                    onRefresh = {
                        viewModel.activeDeviceIP.value?.let { ip -> viewModel.fetchRemoteFiles(ip, viewModel.currentPath.value) }
                    }
                )
            }
            composable("settings") {
                val sharedPrefs = context.getSharedPreferences("lansync_prefs", Context.MODE_PRIVATE)
                val savedName = sharedPrefs.getString("device_name", android.os.Build.MODEL) ?: android.os.Build.MODEL
                val savedDownloadUri = sharedPrefs.getString("download_folder", "") ?: ""
                val savedExposedUri = sharedPrefs.getString("exposed_folder", "") ?: ""

                SettingsScreen(
                    currentDeviceName = savedName,
                    currentDownloadFolderUri = savedDownloadUri,
                    currentExposedFolderUri = savedExposedUri,
                    onSaveName = { name ->
                        sharedPrefs.edit { putString("device_name", name) }
                        runCatching { Bridge.setDeviceName(name) }
                        Toast.makeText(context, "Saved changes!", Toast.LENGTH_SHORT).show()
                    },
                    onUpdateDownloadFolder = { downloadUri ->
                        sharedPrefs.edit { putString("download_folder", downloadUri) }
                        runCatching { Bridge.updateDownloadDir(getRealPathFromURI(downloadUri)) }

                        try {
                            context.contentResolver.takePersistableUriPermission(
                                downloadUri.toUri(),
                                Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                            )
                        } catch (e: Exception) { e.printStackTrace() }
                        Toast.makeText(context, "Changed download folder", Toast.LENGTH_SHORT).show()
                    },
                    onUpdateExposedFolder = { exposedUri ->
                        sharedPrefs.edit { putString("exposed_folder", exposedUri) }

                        if (exposedUri == "ROOT") {
                            runCatching { Bridge.updateExposedDir("ROOT") }
                        } else {
                            runCatching { Bridge.updateExposedDir(getRealPathFromURI(exposedUri)) }
                            try {
                                context.contentResolver.takePersistableUriPermission(
                                    exposedUri.toUri(),
                                    Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                                )
                            } catch (e: Exception) { e.printStackTrace() }
                        }
                        Toast.makeText(context, "Changed exposed folder", Toast.LENGTH_SHORT).show()
                    }
                )
            }
        }
    }
}
