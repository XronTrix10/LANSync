package com.xrontrix.lansync.ui.screens

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.util.LruCache
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.material3.HorizontalDivider
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.foundation.border
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import bridge.Bridge
import com.xrontrix.lansync.ui.theme.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.util.Locale
import kotlin.math.log10
import kotlin.math.pow
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.ui.draw.rotate
import androidx.activity.compose.BackHandler
import androidx.compose.ui.res.painterResource
import com.xrontrix.lansync.R

data class FileInfo(val name: String, val path: String, val size: Long, val isDir: Boolean, val modTime: String = "")

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BrowseScreen(
    activeDeviceIP: String?,
    activeDeviceOS: String,
    activeDeviceName: String,
    currentPath: String,
    parentPath: String,
    files: List<FileInfo>,
    isLoading: Boolean,
    onNavigate: (String) -> Unit,
    onShareClipboardClick: () -> Unit,
    onUploadFiles: (List<Uri>) -> Unit,
    onUploadFolder: (Uri) -> Unit,
    onCreateFolder: (String) -> Unit,
    onDownloadFiles: (List<FileInfo>) -> Unit,
    onRefresh: () -> Unit
) {
    if (activeDeviceIP == null) {
        Box(modifier = Modifier.fillMaxSize().padding(20.dp), contentAlignment = Alignment.Center) {
            Card(
                colors = CardDefaults.cardColors(containerColor = Accent.copy(alpha = 0.1f)),
                border = BorderStroke(1.dp, Accent.copy(alpha = 0.3f)),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Icon(painter = painterResource(R.drawable.filled_computer), contentDescription = "No Device", tint = Accent, modifier = Modifier.size(48.dp))
                    Spacer(modifier = Modifier.height(16.dp))
                    Text("No Device Connected", color = TextPrimary, fontWeight = FontWeight.Bold, fontSize = 18.sp)
                    Spacer(modifier = Modifier.height(8.dp))
                    Text("Please connect to a device to browse files.", color = TextMuted, textAlign = TextAlign.Center, fontSize = 14.sp)
                }
            }
        }
        return
    }

    var selectedFiles by remember { mutableStateOf(setOf<FileInfo>()) }
    var showCreateFolderDialog by remember { mutableStateOf(false) }
    var searchQuery by remember { mutableStateOf("") }
    var isSearchActive by remember { mutableStateOf(false) }
    var sortByRecent by remember { mutableStateOf(false) }
    var isGridView by remember { mutableStateOf(false) }
    var playingFile by remember { mutableStateOf<FileInfo?>(null) }

    LaunchedEffect(activeDeviceIP) {
        playingFile = null
    }

    // ── HOISTED MENU STATE ──
    var showAddMenu by remember { mutableStateOf(false) }

    BackHandler(enabled = currentPath != "/" && currentPath.isNotEmpty()) {
        onNavigate(parentPath.ifEmpty { "/" })
    }

    LaunchedEffect(currentPath) {
        selectedFiles = emptySet()
        searchQuery = ""
        isSearchActive = false
    }

    val displayFiles = remember(files, searchQuery, sortByRecent) {
        val filtered = if (searchQuery.isBlank()) {
            files
        } else {
            files.filter { it.name.contains(searchQuery, ignoreCase = true) }
        }
        filtered.sortedWith(
            Comparator { a, b ->
                if (a.isDir != b.isDir) return@Comparator if (a.isDir) -1 else 1
                if (sortByRecent) {
                    val timeCmp = b.modTime.compareTo(a.modTime)
                    if (timeCmp != 0) return@Comparator timeCmp
                }
                a.name.lowercase(Locale.ROOT).compareTo(b.name.lowercase(Locale.ROOT))
            }
        )
    }

    val filePickerLauncher = rememberLauncherForActivityResult(contract = ActivityResultContracts.GetMultipleContents()) { uris: List<Uri> ->
        if (uris.isNotEmpty()) onUploadFiles(uris)
    }

    val folderPickerLauncher = rememberLauncherForActivityResult(contract = ActivityResultContracts.OpenDocumentTree()) { uri: Uri? ->
        if (uri != null) onUploadFolder(uri)
    }

    if (showCreateFolderDialog) {
        var newFolderName by remember { mutableStateOf("") }
        var folderError by remember { mutableStateOf("") }

        androidx.compose.ui.window.Dialog(
            onDismissRequest = {
                showCreateFolderDialog = false
            },
            properties = androidx.compose.ui.window.DialogProperties(usePlatformDefaultWidth = false)
        ) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = 0.6f))
                    .padding(20.dp),
                contentAlignment = Alignment.Center
            ) {
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = Panel,
                    border = BorderStroke(1.dp, Surface),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
                ) {
                    Column(modifier = Modifier.padding(20.dp)) {
                        Text("Create New Folder", color = TextPrimary, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(modifier = Modifier.height(4.dp))
                        Text("Enter a name for the new folder", color = TextMuted, fontSize = 12.sp)

                        Spacer(modifier = Modifier.height(16.dp))
                        var isFolderFocused by remember { mutableStateOf(false) }

                        OutlinedTextField(
                            value = newFolderName,
                            onValueChange = {
                                newFolderName = it
                                folderError = ""
                            },
                            placeholder = { Text("Vacation Photos", color = TextMuted.copy(alpha = 0.5f), fontSize = 13.sp) },
                            singleLine = true,
                            textStyle = androidx.compose.ui.text.TextStyle(color = TextPrimary, fontSize = 14.sp),
                            colors = OutlinedTextFieldDefaults.colors(
                                focusedBorderColor = Color.Transparent,
                                unfocusedBorderColor = Color.Transparent,
                                focusedContainerColor = BgBase,
                                unfocusedContainerColor = BgBase,
                                focusedTextColor = TextPrimary,
                                unfocusedTextColor = TextPrimary
                            ),
                            shape = RoundedCornerShape(10.dp),
                            modifier = Modifier
                                .fillMaxWidth()
                                .onFocusChanged { isFolderFocused = it.isFocused }
                                .border(
                                    width = 1.dp,
                                    color = if (isFolderFocused) LightAccent else Surface,
                                    shape = RoundedCornerShape(10.dp)
                                )
                        )

                        if (folderError.isNotEmpty()) {
                            Text(folderError, color = RedAccent, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(top = 8.dp))
                        }

                        Spacer(modifier = Modifier.height(24.dp))

                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End, verticalAlignment = Alignment.CenterVertically) {
                            TextButton(
                                onClick = {
                                    showCreateFolderDialog = false
                                }
                            ) {
                                Text("Cancel", color = TextMuted, fontWeight = FontWeight.Medium)
                            }

                            Spacer(modifier = Modifier.width(8.dp))

                            Button(
                                onClick = {
                                    val trimmed = newFolderName.trim()
                                    if (trimmed.isEmpty()) return@Button

                                    if (!trimmed.matches(Regex("^[a-zA-Z0-9 ]+$"))) {
                                        folderError = "Provide valid folder name (alphanumeric only)"
                                        return@Button
                                    }

                                    val exists = files.any { it.isDir && it.name.equals(trimmed, ignoreCase = true) }
                                    if (exists) {
                                        folderError = "Folder with this name already exists"
                                        return@Button
                                    }

                                    onCreateFolder(trimmed)
                                    showCreateFolderDialog = false
                                },
                                enabled = newFolderName.trim().isNotEmpty(),
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = LightAccent.copy(alpha = 0.1f),
                                    contentColor = LightAccent,
                                    disabledContainerColor = LightAccent.copy(alpha = 0.05f),
                                    disabledContentColor = LightAccent.copy(alpha = 0.4f)
                                ),
                                border = BorderStroke(1.dp, if (newFolderName.trim().isNotEmpty()) LightAccent.copy(alpha = 0.3f) else Color.Transparent),
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier.height(36.dp),
                                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 0.dp)
                            ) {
                                Text("Create", fontWeight = FontWeight.Medium, fontSize = 13.sp)
                            }
                        }
                    }
                }
            }
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        Column(modifier = Modifier.fillMaxSize()) {

            Surface(color = BgBase, modifier = Modifier.fillMaxWidth()) {
                if (isSearchActive) {
                    var isSearchFocused by remember { mutableStateOf(false) }

                    OutlinedTextField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        placeholder = { Text("Search files...", color = TextMuted) },
                        singleLine = true,
                        textStyle = androidx.compose.ui.text.TextStyle(color = TextPrimary, fontSize = 14.sp),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = Color.Transparent,
                            unfocusedBorderColor = Color.Transparent,
                            focusedContainerColor = Surface,
                            unfocusedContainerColor = Surface,
                            focusedTextColor = TextPrimary
                        ),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 10.dp)
                            .heightIn(min = 50.dp)
                            .onFocusChanged { isSearchFocused = it.isFocused }
                            .border(
                                width = 1.dp,
                                color = if (isSearchFocused) LightAccent else Surface,
                                shape = RoundedCornerShape(10.dp)
                            ),
                        shape = RoundedCornerShape(10.dp),
                        trailingIcon = {
                            IconButton(
                                onClick = {
                                    if (searchQuery.isNotEmpty()) {
                                        searchQuery = ""
                                    } else {
                                        isSearchActive = false
                                    }
                                }
                            ) {
                                Icon(painter = painterResource(R.drawable.close), contentDescription = "Close", tint = TextMuted)
                            }
                        }
                    )
                } else {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 16.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        DeviceIcon(activeDeviceOS, LightAccent, Modifier.size(20.dp))
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = activeDeviceName,
                            color = TextPrimary,
                            fontWeight = FontWeight.Black,
                            fontSize = 18.sp,
                            maxLines = 1,
                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )

                        Surface(
                            color = if (isGridView) Accent.copy(alpha = 0.15f) else Surface,
                            contentColor = if (isGridView) Accent else TextMuted,
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, if (isGridView) Accent.copy(alpha = 0.35f) else Panel),
                            modifier = Modifier.size(36.dp)
                        ) {
                            IconButton(onClick = { isGridView = !isGridView }) {
                                Icon(
                                    painter = painterResource(if (isGridView) R.drawable.view_list else R.drawable.grid_view),
                                    contentDescription = if (isGridView) "Switch to List view" else "Switch to Grid view",
                                    tint = if (isGridView) Accent else TextMuted,
                                    modifier = Modifier.size(20.dp)
                                )
                            }
                        }

                        Spacer(modifier = Modifier.width(8.dp))

                        Surface(
                            color = if (sortByRecent) Accent.copy(alpha = 0.15f) else Surface,
                            contentColor = if (sortByRecent) Accent else TextMuted,
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, if (sortByRecent) Accent.copy(alpha = 0.35f) else Panel),
                            modifier = Modifier.size(36.dp)
                        ) {
                            IconButton(onClick = { sortByRecent = !sortByRecent }) {
                                Icon(
                                    painter = painterResource(if (sortByRecent) R.drawable.schedule else R.drawable.sort_by_alpha),
                                    contentDescription = if (sortByRecent) "Sorted by Recent" else "Sorted A-Z",
                                    tint = if (sortByRecent) Accent else TextMuted,
                                    modifier = Modifier.size(20.dp)
                                )
                            }
                        }

                        Spacer(modifier = Modifier.width(8.dp))

                        Surface(
                            color = LightAccent.copy(alpha = 0.1f),
                            contentColor = LightAccent,
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, LightAccent.copy(alpha = 0.3f)),
                            modifier = Modifier.size(36.dp)
                        ) {
                            IconButton(onClick = { isSearchActive = true }) {
                                Icon(
                                    painter = painterResource(R.drawable.search),
                                    contentDescription = "Search",
                                    tint = LightAccent,
                                    modifier = Modifier.size(20.dp)
                                )
                            }
                        }
                    }
                }
            }

            if (selectedFiles.isNotEmpty()) {
                Surface(color = Accent.copy(alpha = 0.1f), modifier = Modifier.fillMaxWidth()) {
                    Row(modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                        IconButton(onClick = { selectedFiles = emptySet() }, modifier = Modifier.size(32.dp)) {
                            Icon(painter = painterResource(R.drawable.close), contentDescription = "Clear", tint = TextPrimary)
                        }
                        Spacer(modifier = Modifier.width(12.dp))
                        Text("${selectedFiles.size} selected", color = TextPrimary, fontWeight = FontWeight.Bold, fontSize = 16.sp, modifier = Modifier.weight(1f))
                    }
                }
            } else {
                Surface(color = Surface.copy(alpha = 0.5f), modifier = Modifier.fillMaxWidth()) {
                    Row(modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Surface(color = Accent.copy(alpha = 0.15f), contentColor = Accent, shape = RoundedCornerShape(10.dp), modifier = Modifier.size(36.dp)) {
                            IconButton(onClick = { onNavigate(parentPath.ifEmpty { "/" }) }, enabled = currentPath != "/") {
                                Icon(painter = painterResource(R.drawable.arrowup), contentDescription = "Up", modifier = Modifier.size(20.dp), tint = if (currentPath == "/") TextMuted.copy(alpha = 0.3f) else Accent)
                            }
                        }
                        Spacer(modifier = Modifier.width(12.dp))
                        val displayPath = remember(currentPath) {
                            val cleanPath = currentPath.replace("\\", "/").replace(Regex("/{2,}"), "/")
                            if (cleanPath == "/" || cleanPath.isBlank()) {
                                "/"
                            } else {
                                val segments = cleanPath.trim('/').split("/").filter { it.isNotEmpty() }
                                if (segments.size > 3) {
                                    ".../" + segments.takeLast(3).joinToString("/")
                                } else {
                                    "/" + segments.joinToString("/")
                                }
                            }
                        }

                        Text(
                            text = displayPath,
                            color = TextPrimary,
                            fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace,
                            fontSize = 14.sp,
                            modifier = Modifier.weight(1f),
                            maxLines = 1,
                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        Surface(color = Accent.copy(alpha = 0.15f), contentColor = Accent, shape = RoundedCornerShape(10.dp), modifier = Modifier.size(36.dp)) {
                            IconButton(onClick = onRefresh) { Icon(painter = painterResource(R.drawable.refresh), contentDescription = "Refresh", modifier = Modifier.size(20.dp), tint = Accent) }
                        }
                    }
                }
            }
            HorizontalDivider(Modifier, DividerDefaults.Thickness, color = Panel)

            if (isLoading) {
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(color = Accent)
                }
            } else if (displayFiles.isEmpty()) {
                Box(
                    modifier = Modifier.fillMaxSize().padding(horizontal = 32.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = Surface.copy(alpha = 0.5f),
                        border = BorderStroke(1.dp, Panel),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            modifier = Modifier.padding(32.dp)
                        ) {
                            if (isSearchActive && searchQuery.isNotBlank()) {
                                Icon(painter = painterResource(R.drawable.search), contentDescription = null, modifier = Modifier.size(48.dp), tint = TextMuted.copy(alpha = 0.5f))
                                Spacer(modifier = Modifier.height(12.dp))
                                Text("No matching files found", color = TextPrimary, fontSize = 16.sp, fontWeight = FontWeight.Medium)
                            } else {
                                Icon(painter = painterResource(R.drawable.outlined_folder), contentDescription = null, modifier = Modifier.size(48.dp), tint = Accent.copy(alpha = 0.5f))
                                Spacer(modifier = Modifier.height(12.dp))
                                Text("This folder is empty", color = TextPrimary, fontSize = 16.sp, fontWeight = FontWeight.Bold)
                                Spacer(modifier = Modifier.height(4.dp))
                                Text("No files yet, upload some", color = TextMuted, fontSize = 13.sp)
                            }
                        }
                    }
                }
            } else if (isGridView) {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(minSize = 112.dp),
                    contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 12.dp, bottom = 96.dp),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxSize()
                ) {
                    items(displayFiles) { file ->
                        val isSelected = selectedFiles.contains(file)
                        FileGridItem(
                            ip = activeDeviceIP,
                            file = file,
                            isSelected = isSelected,
                            onPlay = { playingFile = file },
                            onClick = {
                                if (file.isDir) onNavigate(file.path)
                                else selectedFiles = if (isSelected) selectedFiles - file else selectedFiles + file
                            }
                        )
                    }
                }
            } else {
                LazyColumn(contentPadding = PaddingValues(bottom = 80.dp)) {
                    items(displayFiles) { file ->
                        val isSelected = selectedFiles.contains(file)
                        FileRowItem(
                            file = file, isSelected = isSelected,
                            onPlay = { playingFile = file },
                            onClick = {
                                if (file.isDir) onNavigate(file.path)
                                else selectedFiles = if (isSelected) selectedFiles - file else selectedFiles + file
                            }
                        )
                    }
                }
            }
        }

        // ── SPEED DIAL CLICK CATCHER (Dims background & closes menu) ──
        androidx.compose.animation.AnimatedVisibility(
            visible = showAddMenu,
            enter = androidx.compose.animation.fadeIn(),
            exit = androidx.compose.animation.fadeOut()
        ) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = 0.4f))
                    .clickable(
                        interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                        indication = null
                    ) { showAddMenu = false }
            )
        }

        // ─── FLOATING ACTION BUTTONS ───
        Column(modifier = Modifier.align(Alignment.BottomEnd).padding(16.dp), horizontalAlignment = Alignment.End) {

            SmallFloatingActionButton(
                onClick = onShareClipboardClick,
                containerColor = Surface,
                contentColor = Purple,
                elevation = FloatingActionButtonDefaults.elevation(
                    defaultElevation = 6.dp,
                    pressedElevation = 2.dp
                ),
                modifier = Modifier.padding(bottom = 12.dp),
                shape = RoundedCornerShape(12.dp)
            ) {
                Icon(painter = painterResource(R.drawable.content_paste_go), contentDescription = "Share Clipboard")
            }

            if (selectedFiles.isNotEmpty()) {
                FloatingActionButton(
                    onClick = {
                        onDownloadFiles(selectedFiles.toList())
                        selectedFiles = emptySet()
                    },
                    containerColor = LightAccent,
                    contentColor = BgBase,
                    shape = RoundedCornerShape(16.dp)
                ) {
                    Icon(
                        painter = painterResource(id = R.drawable.download),
                        contentDescription = "Download",
                        modifier = Modifier.size(24.dp)
                    )
                }
            } else {
                val rotation by animateFloatAsState(targetValue = if (showAddMenu) 45f else 0f, label = "rotate")
                val cornerRadius by animateDpAsState(targetValue = if (showAddMenu) 50.dp else 16.dp, label = "shape")
                val fabColor by animateColorAsState(targetValue = if (showAddMenu) Accent.copy(alpha = 0.6f) else Accent, label = "color")

                // ── SEPARATED FLOATING ITEMS (Speed Dial) ──
                androidx.compose.animation.AnimatedVisibility(
                    visible = showAddMenu,
                    enter = androidx.compose.animation.fadeIn() + androidx.compose.animation.slideInVertically(initialOffsetY = { it / 2 }),
                    exit = androidx.compose.animation.fadeOut() + androidx.compose.animation.slideOutVertically(targetOffsetY = { it / 2 })
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                        horizontalAlignment = Alignment.End,
                        modifier = Modifier.padding(bottom = 16.dp)
                    ) {

                        // 1. Upload File Button
                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            color = Panel,
                            shadowElevation = 6.dp
                        ) {
                            Row(
                                modifier = Modifier.clickable { showAddMenu = false; filePickerLauncher.launch("*/*") }.padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text("Upload File", color = TextPrimary, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                                Spacer(modifier = Modifier.width(12.dp))
                                Icon(painter = painterResource(R.drawable.upload_file), tint = Accent, contentDescription = null, modifier = Modifier.size(22.dp))
                            }
                        }

                        // 2. Upload Folder Button
                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            color = Panel,
                            shadowElevation = 6.dp
                        ) {
                            Row(
                                modifier = Modifier.clickable { showAddMenu = false; folderPickerLauncher.launch(null) }.padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text("Upload Folder", color = TextPrimary, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                                Spacer(modifier = Modifier.width(12.dp))
                                Icon(painter = painterResource(R.drawable.filled_folder), tint = Purple, contentDescription = null, modifier = Modifier.size(22.dp))
                            }
                        }

                        // 3. Create Folder Button
                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            color = Panel,
                            shadowElevation = 6.dp
                        ) {
                            Row(
                                modifier = Modifier.clickable { showAddMenu = false; showCreateFolderDialog = true }.padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text("Create Folder", color = TextPrimary, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                                Spacer(modifier = Modifier.width(12.dp))
                                Icon(painter = painterResource(R.drawable.create_new_folder), tint = LightAccent, contentDescription = null, modifier = Modifier.size(22.dp))
                            }
                        }
                    }
                }

                // ── MAIN '+' BUTTON ──
                FloatingActionButton(
                    onClick = { showAddMenu = !showAddMenu },
                    containerColor = fabColor,
                    contentColor = BgBase,
                    shape = RoundedCornerShape(cornerRadius)
                ) {
                    Icon(
                        painter = painterResource(R.drawable.add),
                        contentDescription = "Add Actions",
                        modifier = Modifier.rotate(rotation)
                    )
                }
            }
        }
    }

    playingFile?.let { media ->
        val ext = getFileExtension(media.name)
        val isVideo = ext in FileTypes.video
        val token = remember(activeDeviceIP, media.path) {
            runCatching { Bridge.getSessionToken(activeDeviceIP) }.getOrDefault("")
        }
        if (token.isNotEmpty()) {
            val encodedPath = remember(media.path) {
                URLEncoder.encode(media.path, "UTF-8").replace("+", "%20")
            }
            val encodedToken = remember(token) {
                URLEncoder.encode(token, "UTF-8")
            }
            MediaPlayerDialog(
                file = media,
                streamUrl = "http://$activeDeviceIP:34931/api/files/stream?path=$encodedPath&token=$encodedToken",
                isVideo = isVideo,
                onDismiss = { playingFile = null },
                onDownloadInstead = {
                    playingFile = null
                    onDownloadFiles(listOf(it))
                }
            )
        } else {
            playingFile = null
        }
    }
}

@Suppress("SpellCheckingInspection")
private object FileTypes {
    val image   = setOf("jpg", "jpeg", "png", "gif", "webp", "heic", "svg", "bmp", "ico", "tiff")
    val video   = setOf("mp4", "mov", "avi", "mkv", "webm", "flv", "wmv", "m4v", "3gp")
    val audio   = setOf("mp3", "flac", "wav", "aac", "ogg", "m4a", "opus", "wma")
    val archive = setOf("zip", "rar", "tar", "gz", "bz2", "7z", "xz", "dmg", "iso", "apk")
    val code    = setOf("js", "ts", "tsx", "jsx", "py", "go", "rs", "java", "kt", "swift", "c", "cpp", "h", "cs", "php", "rb", "sh", "bash", "json", "yaml", "yml", "toml", "xml", "html", "css", "scss", "sql")
    val doc     = setOf("txt", "md", "pdf", "doc", "docx", "rtf", "pages", "odt", "epub")
    val sheet   = setOf("xls", "xlsx", "csv", "numbers", "ods")
}

fun getFileExtension(name: String): String = name.substringAfterLast('.', "").lowercase()

@Composable
fun DynamicFileIcon(name: String, isDir: Boolean, modifier: Modifier = Modifier) {
    val ext = getFileExtension(name)
    val icon = when {
        isDir                    -> painterResource(R.drawable.outlined_folder)
        ext in FileTypes.image   -> painterResource(R.drawable.image)
        ext in FileTypes.video   -> painterResource(R.drawable.movie)
        ext in FileTypes.audio   -> painterResource(R.drawable.audio_file)
        ext in FileTypes.archive -> painterResource(R.drawable.archive)
        ext in FileTypes.code    -> painterResource(R.drawable.code)
        ext in FileTypes.doc     -> painterResource(R.drawable.description)
        ext in FileTypes.sheet   -> painterResource(R.drawable.list_alt)
        else                     -> painterResource(R.drawable.unknown_file)
    }
    val tint = when {
        isDir                    -> Accent
        ext in FileTypes.image   -> Purple
        ext in FileTypes.video   -> Color(0xFFF87171)
        ext in FileTypes.audio   -> Color(0xFF34D399)
        ext in FileTypes.archive -> Color(0xFFF0A44A)
        ext in FileTypes.code    -> Color(0xFF00C9A7)
        ext in FileTypes.doc     -> Color(0xFF93C5FD)
        ext in FileTypes.sheet   -> Color(0xFF6EE7B7)
        else                     -> TextMuted
    }
    Icon(painter = icon, contentDescription = null, tint = tint, modifier = modifier)
}

@Composable
fun DeviceIcon(os: String, tint: Color, modifier: Modifier = Modifier) {
    val lower = os.lowercase()
    val icon = when (lower) {
        "android", "ios" -> painterResource(R.drawable.mobile)
        "windows", "darwin", "linux", "mac" -> painterResource(R.drawable.outlined_computer)
        else -> painterResource(R.drawable.devices)
    }
    Icon(icon, contentDescription = "Device", tint = tint, modifier = modifier)
}

private object ThumbnailMemoryCache {
    private val cache = LruCache<String, Bitmap>(64)

    fun get(key: String): Bitmap? = cache.get(key)
    fun put(key: String, bitmap: Bitmap) {
        cache.put(key, bitmap)
    }
}

private suspend fun fetchThumbnailBitmap(ip: String, filePath: String): Bitmap? {
    val cacheKey = "$ip|$filePath"
    ThumbnailMemoryCache.get(cacheKey)?.let { return it }

    return withContext(Dispatchers.IO) {
        runCatching {
            val token = Bridge.getSessionToken(ip)
            if (token.isEmpty()) return@runCatching null
            val encodedPath = URLEncoder.encode(filePath, "UTF-8").replace("+", "%20")
            val encodedToken = URLEncoder.encode(token, "UTF-8")
            val url = URL("http://$ip:34931/api/files/thumbnail?path=$encodedPath&token=$encodedToken")
            val conn = url.openConnection() as HttpURLConnection
            conn.requestMethod = "GET"
            conn.connectTimeout = 3000
            conn.readTimeout = 5000
            if (conn.responseCode != 200) {
                conn.disconnect()
                return@runCatching null
            }
            val bitmap = conn.inputStream.use { BitmapFactory.decodeStream(it) }
            conn.disconnect()
            if (bitmap != null) ThumbnailMemoryCache.put(cacheKey, bitmap)
            bitmap
        }.getOrNull()
    }
}

@Composable
fun FileGridItem(ip: String, file: FileInfo, isSelected: Boolean, onPlay: () -> Unit = {}, onClick: () -> Unit) {
    val ext = getFileExtension(file.name)
    val isPreviewable = !file.isDir && (ext in FileTypes.image || ext in FileTypes.video)
    val isVideo = !file.isDir && ext in FileTypes.video
    val isStreamable = !file.isDir && (ext in FileTypes.video || ext in FileTypes.audio)

    var thumbnail by remember(ip, file.path) {
        mutableStateOf(if (isPreviewable) ThumbnailMemoryCache.get("$ip|${file.path}") else null)
    }

    LaunchedEffect(ip, file.path, isPreviewable) {
        if (isPreviewable && thumbnail == null) {
            thumbnail = fetchThumbnailBitmap(ip, file.path)
        }
    }

    Surface(
        shape = RoundedCornerShape(12.dp),
        color = if (isSelected) Accent.copy(alpha = 0.14f) else Surface,
        border = BorderStroke(1.dp, if (isSelected) Accent else Panel),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
    ) {
        Column {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(1f)
                    .background(BgBase.copy(alpha = 0.6f))
                    .clip(RoundedCornerShape(topStart = 12.dp, topEnd = 12.dp)),
                contentAlignment = Alignment.Center
            ) {
                val bmp = thumbnail
                if (bmp != null) {
                    Image(
                        bitmap = bmp.asImageBitmap(),
                        contentDescription = file.name,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize()
                    )
                    if (isVideo) {
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(Color.Black.copy(alpha = 0.25f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                painter = painterResource(R.drawable.movie),
                                contentDescription = "Video",
                                tint = Color.White,
                                modifier = Modifier.size(24.dp)
                            )
                        }
                    }
                } else {
                    DynamicFileIcon(name = file.name, isDir = file.isDir, modifier = Modifier.size(36.dp))
                }

                if (isSelected) {
                    Icon(
                        painter = painterResource(R.drawable.filled_check_circle),
                        contentDescription = "Selected",
                        tint = Accent,
                        modifier = Modifier
                            .align(Alignment.TopEnd)
                            .padding(6.dp)
                            .size(20.dp)
                    )
                } else if (isStreamable) {
                    Surface(
                        onClick = onPlay,
                        shape = androidx.compose.foundation.shape.CircleShape,
                        color = BgBase.copy(alpha = 0.8f),
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .padding(6.dp)
                            .size(28.dp)
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                painter = painterResource(R.drawable.play_arrow),
                                contentDescription = "Stream",
                                tint = Accent,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
            }

            Column(modifier = Modifier.padding(horizontal = 8.dp, vertical = 6.dp)) {
                Text(
                    text = file.name,
                    color = if (isSelected) Accent else if (file.isDir) TextPrimary else TextMuted,
                    fontSize = 11.sp,
                    fontWeight = if (file.isDir || isSelected) FontWeight.SemiBold else FontWeight.Normal,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = if (file.isDir) "Folder" else formatSize(file.size),
                    color = TextMuted.copy(alpha = 0.7f),
                    fontSize = 10.sp,
                    fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace
                )
            }
        }
    }
}

@Composable
fun FileRowItem(file: FileInfo, isSelected: Boolean, onPlay: () -> Unit = {}, onClick: () -> Unit) {
    val ext = getFileExtension(file.name)
    val isStreamable = !file.isDir && (ext in FileTypes.video || ext in FileTypes.audio)
    Row(
        modifier = Modifier.fillMaxWidth().background(if (isSelected) Accent.copy(alpha = 0.1f) else Color.Transparent)
            .clickable(onClick = onClick).padding(horizontal = 20.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (isSelected) {
            Icon(painter = painterResource(R.drawable.filled_check_circle), contentDescription = "Selected", tint = Accent, modifier = Modifier.size(24.dp))
        } else {
            DynamicFileIcon(name = file.name, isDir = file.isDir, modifier = Modifier.size(24.dp))
        }
        Spacer(modifier = Modifier.width(16.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                file.name,
                color = if (file.isDir) TextPrimary else (if (isSelected) Accent else TextMuted),
                fontSize = 14.sp,
                fontWeight = if (file.isDir || isSelected) FontWeight.SemiBold else FontWeight.Normal,
                maxLines = 1,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis
            )
            if (!file.isDir) Text(formatSize(file.size), color = TextMuted.copy(alpha = 0.7f), fontSize = 11.sp, fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace, modifier = Modifier.padding(top = 2.dp))
        }
        if (isStreamable) {
            IconButton(
                onClick = onPlay,
                modifier = Modifier.size(32.dp)
            ) {
                Icon(
                    painter = painterResource(R.drawable.play_arrow),
                    contentDescription = "Stream",
                    tint = Accent,
                    modifier = Modifier.size(22.dp)
                )
            }
        }
    }
    HorizontalDivider(
        modifier = Modifier.padding(start = 60.dp),
        thickness = DividerDefaults.Thickness,
        color = Panel
    )
}

fun formatSize(size: Long): String {
    if (size <= 0) return "0 B"

    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    val digitGroups = (log10(size.toDouble()) / log10(1024.0)).toInt().coerceIn(0, units.lastIndex)

    return String.format(
        Locale.US,
        "%.1f %s",
        size / 1024.0.pow(digitGroups.toDouble()),
        units[digitGroups]
    )
}