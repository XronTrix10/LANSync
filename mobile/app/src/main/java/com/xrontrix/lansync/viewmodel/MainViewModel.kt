package com.xrontrix.lansync.viewmodel

import android.app.Application
import android.content.Context
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.widget.Toast
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.lifecycle.AndroidViewModel
import bridge.Bridge
import bridge.BridgeCallback
import com.xrontrix.lansync.data.DirectShareHelper
import com.xrontrix.lansync.data.PreferencesManager
import com.xrontrix.lansync.data.RecentDevice
import com.xrontrix.lansync.network.FileTransferManager
import com.xrontrix.lansync.network.NotificationHelper
import com.xrontrix.lansync.ui.screens.FileInfo
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

data class DiscoveredDevice(
    val ip: String,
    val deviceName: String,
    val os: String,
    val deviceId: String = ""
)

data class IncomingConnectionRequest(
    val ip: String,
    val deviceName: String,
    val os: String,
    val deviceId: String = ""
)

data class ConnectedDevice(
    val ip: String,
    val name: String,
    val os: String = "windows",
    val deviceId: String = ""
)

data class ActiveTransfer(
    val id: String,
    val filename: String,
    val total: Long,
    val transferred: Long,
    val percent: Int,
    val speedMBps: Double,
    val etaSeconds: Int,
    val direction: String // "upload" (sending) or "download" (receiving)
)

class MainViewModel(application: Application) : AndroidViewModel(application), BridgeCallback {

    private val context: Context get() = getApplication<Application>().applicationContext
    private fun runOnUiThread(action: () -> Unit) = Handler(Looper.getMainLooper()).post(action)

    val isNetworkAvailable = mutableStateOf(false)
    val currentLocalIP = mutableStateOf<String?>(null)

    val connectedDevices = mutableStateOf<List<ConnectedDevice>>(emptyList())
    val activeDeviceIP = mutableStateOf<String?>(null)
    val isConnecting = mutableStateOf(false)
    val activeDeviceOS = mutableStateOf("windows")
    val incomingRequest = mutableStateOf<IncomingConnectionRequest?>(null)
    val incomingAutoConnectRequest = mutableStateOf<Triple<String, String, String>?>(null)

    val recentDevicesState = mutableStateOf<List<RecentDevice>>(emptyList())
    val currentPath = mutableStateOf("/")
    val parentPath = mutableStateOf("")
    val remoteFiles = mutableStateOf<List<FileInfo>>(emptyList())
    val isLoadingFiles = mutableStateOf(false)
    val discoveredDevices = mutableStateOf<List<DiscoveredDevice>>(emptyList())
    val activeTransfers = mutableStateOf<Map<String, ActiveTransfer>>(emptyMap())
    val pendingShareUris = mutableStateOf<List<Uri>>(emptyList())
    val pendingShareText = mutableStateOf<String?>(null)
    val clearIPInputTrigger = mutableIntStateOf(0)

    private lateinit var prefsManager: PreferencesManager
    private lateinit var transferManager: FileTransferManager

    // Tracks in-flight auto-connect requests so we don't fire duplicate simultaneous calls.
    private val autoConnectInFlight = java.util.Collections.synchronizedSet(mutableSetOf<String>())

    var onToggleForegroundService: ((Boolean) -> Unit)? = null
    var onTransferWakeLockChanged: ((Boolean) -> Unit)? = null
    private var wakeLockCount = 0
    private val wakeLockLock = Any()

    fun acquireWakeLock() {
        val shouldAcquire = synchronized(wakeLockLock) {
            wakeLockCount++
            wakeLockCount == 1
        }
        if (shouldAcquire) {
            runOnUiThread { onTransferWakeLockChanged?.invoke(true) }
        }
    }

    fun releaseWakeLock(count: Int = 1) {
        val shouldRelease = synchronized(wakeLockLock) {
            val wasActive = wakeLockCount > 0
            wakeLockCount = (wakeLockCount - count).coerceAtLeast(0)
            wasActive && wakeLockCount == 0
        }
        if (shouldRelease) {
            runOnUiThread { onTransferWakeLockChanged?.invoke(false) }
        }
    }

    fun initialize(prefs: PreferencesManager, transfer: FileTransferManager) {
        prefsManager = prefs
        transferManager = transfer
        recentDevicesState.value = prefsManager.getRecentDevices()
        refreshDirectShareShortcuts()
    }

    private fun addConnectedDevice(ip: String, name: String, os: String, deviceId: String) {
        val current = connectedDevices.value.toMutableList()
        current.removeAll {
            it.ip == ip || (deviceId.isNotEmpty() && it.deviceId == deviceId)
        }
        current.add(ConnectedDevice(ip = ip, name = name, os = os, deviceId = deviceId))
        connectedDevices.value = current.sortedWith(
            compareBy({ it.name.lowercase() }, { it.ip })
        )
        if (activeDeviceIP.value == null || activeDeviceIP.value == ip) {
            activeDeviceIP.value = ip
            activeDeviceOS.value = os
        }
        onToggleForegroundService?.invoke(true)
    }

    private fun removeConnectedDevice(ip: String) {
        connectedDevices.value = connectedDevices.value.filterNot { it.ip == ip }
        if (activeDeviceIP.value == ip) {
            val next = connectedDevices.value.firstOrNull()
            activeDeviceIP.value = next?.ip
            activeDeviceOS.value = next?.os ?: "windows"
            currentPath.value = "/"
            parentPath.value = ""
            remoteFiles.value = emptyList()
        }
        if (connectedDevices.value.isEmpty()) {
            onToggleForegroundService?.invoke(false)
        }
    }

    fun selectActiveDevice(ip: String) {
        val target = connectedDevices.value.find { it.ip == ip } ?: return
        if (activeDeviceIP.value == ip) return
        activeDeviceIP.value = target.ip
        activeDeviceOS.value = target.os
        currentPath.value = "/"
        parentPath.value = ""
        remoteFiles.value = emptyList()
    }

    private fun isDeviceConnected(ip: String, deviceId: String = ""): Boolean {
        if (connectedDevices.value.any { it.ip == ip || (deviceId.isNotEmpty() && it.deviceId == deviceId) }) {
            return true
        }
        return runCatching { Bridge.getSessionToken(ip).isNotEmpty() }.getOrDefault(false)
    }

    private fun refreshDirectShareShortcuts() {
        DirectShareHelper.updateShortcuts(context, activeDeviceIP.value, recentDevicesState.value)
    }

    fun handleIncomingShare(uris: List<Uri>, text: String?, targetIp: String?) {
        if (uris.isEmpty() && text.isNullOrBlank()) return
        if (!targetIp.isNullOrBlank()) {
            sendSharedItemsToDevice(targetIp, uris, text)
            return
        }
        pendingShareUris.value = uris
        pendingShareText.value = text
    }

    fun dismissPendingShare() {
        pendingShareUris.value = emptyList()
        pendingShareText.value = null
    }

    fun sendSharedItemsToDevice(
        ip: String,
        uris: List<Uri> = pendingShareUris.value,
        text: String? = pendingShareText.value
    ) {
        pendingShareUris.value = emptyList()
        pendingShareText.value = null

        val dispatch = {
            if (uris.isNotEmpty()) {
                transferManager.uploadFiles(
                    ip = ip,
                    currentPath = "/",
                    uris = uris,
                    toDownloads = true,
                    onComplete = {},
                    onWakeLockChanged = { acquire -> if (acquire) acquireWakeLock() else releaseWakeLock() }
                )
            } else if (!text.isNullOrBlank()) {
                Thread {
                    try {
                        Bridge.shareMobileClipboard(ip, "34931", text.toByteArray(Charsets.UTF_8), "text/plain")
                        runOnUiThread { Toast.makeText(context, "Sent text to device!", Toast.LENGTH_SHORT).show() }
                    } catch (e: Exception) {
                        runOnUiThread { Toast.makeText(context, "Share failed: ${e.message}", Toast.LENGTH_LONG).show() }
                    }
                }.start()
            }
        }

        val isAlreadyConnected = activeDeviceIP.value == ip || runCatching { Bridge.getSessionToken(ip).isNotEmpty() }.getOrDefault(false)
        if (isAlreadyConnected) {
            val deviceName = recentDevicesState.value.find { it.ip == ip }?.name
                ?: discoveredDevices.value.find { it.ip == ip }?.deviceName
                ?: "Device"
            activeDeviceIP.value = ip
            runOnUiThread {
                Toast.makeText(context, "$deviceName is already connected", Toast.LENGTH_SHORT).show()
            }
            dispatch()
        } else {
            connectToDevice(ip) { connected ->
                if (connected) {
                    dispatch()
                }
            }
        }
    }

    fun removeRecentDevice(ip: String) {
        prefsManager.removeDevice(ip)
        recentDevicesState.value = prefsManager.getRecentDevices()
        refreshDirectShareShortcuts()
        Toast.makeText(context, "Device removed", Toast.LENGTH_SHORT).show()
    }

    fun toggleAutoConnect(ip: String, deviceId: String, enable: Boolean) {
        Thread {
            try {
                if (enable) {
                    runOnUiThread { Toast.makeText(context, "Sending request...", Toast.LENGTH_SHORT).show() }
                    Bridge.requestAutoConnect(ip)
                    runOnUiThread {
                        prefsManager.updateAutoConnect(deviceId, true, fallbackIp = ip)
                        recentDevicesState.value = prefsManager.getRecentDevices()
                        Toast.makeText(context, "Auto-Connect Enabled!", Toast.LENGTH_SHORT).show()
                    }
                } else {
                    runOnUiThread { Toast.makeText(context, "Disabling...", Toast.LENGTH_SHORT).show() }
                    Bridge.disableAutoConnect(ip)
                    runOnUiThread {
                        prefsManager.updateAutoConnect(deviceId, false, fallbackIp = ip)
                        recentDevicesState.value = prefsManager.getRecentDevices()
                        Toast.makeText(context, "Auto-Connect Disabled", Toast.LENGTH_SHORT).show()
                    }
                }
            } catch (e: Exception) {
                runOnUiThread { Toast.makeText(context, "Failed: ${e.message}", Toast.LENGTH_SHORT).show() }
            }
        }.start()
    }

    fun resolveAutoConnect(accept: Boolean) {
        val req = incomingAutoConnectRequest.value ?: return
        Thread { Bridge.resolveAutoConnect(req.first, accept) }.start()

        if (accept) {
            prefsManager.updateAutoConnect(req.third, true, fallbackIp = req.first, fallbackName = req.second)
            recentDevicesState.value = prefsManager.getRecentDevices()
            Toast.makeText(context, "Auto-Connect enabled for ${req.second}", Toast.LENGTH_SHORT).show()
        }
        incomingAutoConnectRequest.value = null
    }

    fun connectToDevice(ip: String, onResult: (Boolean) -> Unit) {
        val cleanIp = ip.substringBefore(":").trim()
        val isAlreadyConnected = activeDeviceIP.value == cleanIp || runCatching { Bridge.getSessionToken(cleanIp).isNotEmpty() }.getOrDefault(false)
        if (isAlreadyConnected) {
            val deviceName = recentDevicesState.value.find { it.ip == cleanIp }?.name
                ?: discoveredDevices.value.find { it.ip == cleanIp }?.deviceName
                ?: "Device"
            activeDeviceIP.value = cleanIp
            runOnUiThread {
                Toast.makeText(context, "$deviceName is already connected", Toast.LENGTH_SHORT).show()
            }
            onResult(true)
            return
        }

        runOnUiThread {
            isConnecting.value = true
            Toast.makeText(context, "Asking to connect...", Toast.LENGTH_SHORT).show()
        }

        Thread {
            try {
                val identity = fetchDeviceIdentity(ip)
                val os = identity?.second ?: "windows"
                val deviceIdFallback = identity?.third ?: ""

                val responseJsonStr = Bridge.requestConnection(ip, "34931")

                runOnUiThread {
                    isConnecting.value = false
                    if (responseJsonStr.isNotEmpty()) {
                        val json = JSONObject(responseJsonStr)
                        val connectedDeviceName = json.optString("deviceName", "Unknown Device")
                        val deviceId = json.optString("deviceId", deviceIdFallback)

                        activeDeviceOS.value = os
                        activeDeviceIP.value = ip
                        prefsManager.saveRecentDevice(ip, connectedDeviceName, os, deviceId)
                        recentDevicesState.value = prefsManager.getRecentDevices()
                        addConnectedDevice(ip, connectedDeviceName, os, deviceId)
                        activeDeviceIP.value = ip
                        activeDeviceOS.value = os
                        refreshDirectShareShortcuts()
                        clearIPInputTrigger.intValue++
                        NotificationHelper.showDeviceConnected(context, connectedDeviceName)
                        Toast.makeText(context, "Connected securely!", Toast.LENGTH_SHORT).show()
                        onResult(true)
                    } else {
                        Toast.makeText(context, "Connection declined", Toast.LENGTH_SHORT).show()
                        onResult(false)
                    }
                }
            } catch (e: Exception) {
                runOnUiThread {
                    isConnecting.value = false
                    Toast.makeText(context, "Failed: ${e.message}", Toast.LENGTH_SHORT).show()
                    onResult(false)
                }
            }
        }.start()
    }

    fun disconnectFromDevice(ip: String) {
        val recent = recentDevicesState.value.find { it.ip == ip }
        if (recent?.autoConnect == true) {
            runOnUiThread {
                Toast.makeText(context, "Disable Auto-Connect first to disconnect", Toast.LENGTH_SHORT).show()
            }
            return
        }
        val deviceName = recent?.name
            ?: connectedDevices.value.find { it.ip == ip }?.name
            ?: "Device"
        try { Bridge.disconnectDevice(ip) } catch (e: Exception) { e.printStackTrace() }
        val wasSelected = activeDeviceIP.value == ip
        val droppedCount = if (wasSelected) activeTransfers.value.size else 0
        if (wasSelected) {
            activeTransfers.value = emptyMap()
            if (droppedCount > 0) releaseWakeLock(droppedCount)
        }
        removeConnectedDevice(ip)
        refreshDirectShareShortcuts()
        NotificationHelper.showDeviceDisconnected(context, deviceName)
        Toast.makeText(context, "$deviceName disconnected", Toast.LENGTH_SHORT).show()
    }

    private fun fetchDeviceIdentity(ip: String): Triple<String, String, String>? {
        return try {
            val url = URL("http://$ip:34931/api/identify")
            val connection = url.openConnection() as HttpURLConnection
            connection.requestMethod = "GET"
            connection.connectTimeout = 2000
            connection.readTimeout = 2000
            val response = connection.inputStream.bufferedReader().use { it.readText() }
            val json = JSONObject(response)
            Triple(json.optString("deviceName", "Unknown"), json.optString("os", "windows"), json.optString("deviceId", ""))
        } catch (_: Exception) { null }
    }

    override fun onConnectionRequested(ip: String?, deviceName: String?) {
        if (ip == null || deviceName == null) return

        val isAlreadyConnected = activeDeviceIP.value == ip || runCatching { Bridge.getSessionToken(ip).isNotEmpty() }.getOrDefault(false)
        if (isAlreadyConnected) {
            runOnUiThread {
                activeDeviceIP.value = ip
                Toast.makeText(context, "$deviceName is already connected", Toast.LENGTH_SHORT).show()
            }
            return
        }

        val savedDevice = prefsManager.getRecentDevices().find { it.ip == ip || it.name == deviceName }

        // ── INBOUND AUTO-CONNECT CHECK ──
        if (savedDevice != null && savedDevice.autoConnect) {
            runOnUiThread {
                Bridge.resolveConnection(ip, true)
                prefsManager.saveRecentDevice(ip, deviceName, savedDevice.os, savedDevice.deviceId, true)
                recentDevicesState.value = prefsManager.getRecentDevices()
                addConnectedDevice(ip, deviceName, savedDevice.os, savedDevice.deviceId)
                refreshDirectShareShortcuts()
                NotificationHelper.showDeviceConnected(context, deviceName)
                Toast.makeText(context, "Auto-connected to $deviceName", Toast.LENGTH_SHORT).show()
            }
            return
        }

        // ── FALLBACK TO MANUAL PROMPT ──
        Thread {
            val identity = fetchDeviceIdentity(ip)
            val os = identity?.second ?: "windows"
            val deviceId = identity?.third ?: savedDevice?.deviceId ?: ""
            runOnUiThread { incomingRequest.value = IncomingConnectionRequest(ip, deviceName, os, deviceId) }
        }.start()
    }

    override fun onDevicesDiscovered(jsonString: String?) {
        if (jsonString.isNullOrBlank() || jsonString == "null") {
            runOnUiThread { discoveredDevices.value = emptyList() }
            return
        }
        Thread {
            try {
                val jsonArray = JSONArray(jsonString)
                val devs = mutableListOf<DiscoveredDevice>()
                for (i in 0 until jsonArray.length()) {
                    val obj = jsonArray.getJSONObject(i)
                    devs.add(DiscoveredDevice(
                        ip = obj.getString("ip"),
                        deviceName = obj.getString("deviceName"),
                        os = obj.getString("os"),
                        deviceId = obj.optString("deviceId", "")
                    ))
                }
                val myIPs = currentLocalIP.value ?: ""
                val myId = prefsManager.getLocalDeviceId()

                val filteredDevs = devs.filter {
                    it.deviceId != myId &&
                            it.ip != myIPs &&
                            it.ip != "127.0.0.1" &&
                            !it.ip.startsWith("192.0.0.")
                }.sortedWith(
                    compareBy({ it.deviceName.lowercase() }, { it.ip })
                )

                runOnUiThread { discoveredDevices.value = filteredDevs }

                val recentList = prefsManager.getRecentDevices()

                filteredDevs.forEach { availableDevice ->
                    if (isDeviceConnected(availableDevice.ip, availableDevice.deviceId)) {
                        return@forEach
                    }
                    val savedDevice = recentList.find {
                        (availableDevice.deviceId.isNotEmpty() && it.deviceId == availableDevice.deviceId) ||
                            it.ip == availableDevice.ip
                    }
                    if (savedDevice != null && savedDevice.autoConnect) {
                        if (myId > availableDevice.deviceId) {
                            val lockKey = availableDevice.deviceId.ifEmpty { availableDevice.ip }
                            if (autoConnectInFlight.add(lockKey)) {
                                runOnUiThread {
                                    connectToDevice(availableDevice.ip) {
                                        autoConnectInFlight.remove(lockKey)
                                    }
                                }
                            }
                        }
                    }
                }
            } catch (e: Exception) { e.printStackTrace() }
        }.start()
    }

    override fun onAutoConnectRequested(ip: String?, deviceName: String?, deviceId: String?) {
        if (ip == null || deviceName == null || deviceId == null) return
        runOnUiThread { incomingAutoConnectRequest.value = Triple(ip, deviceName, deviceId) }
    }

    override fun onAutoConnectDisabled(ip: String?, deviceName: String?, deviceId: String?) {
        if (deviceId == null && ip == null) return
        runOnUiThread {
            prefsManager.updateAutoConnect(deviceId ?: "", false, fallbackIp = ip ?: "")
            recentDevicesState.value = prefsManager.getRecentDevices()
            Toast.makeText(context, "Auto-Connect disabled by $deviceName", Toast.LENGTH_SHORT).show()
        }
    }

    fun acceptIncomingConnection() {
        val req = incomingRequest.value ?: return
        Bridge.resolveConnection(req.ip, true)
        prefsManager.saveRecentDevice(req.ip, req.deviceName, req.os, req.deviceId)
        recentDevicesState.value = prefsManager.getRecentDevices()
        addConnectedDevice(req.ip, req.deviceName, req.os, req.deviceId)
        activeDeviceIP.value = req.ip
        activeDeviceOS.value = req.os
        refreshDirectShareShortcuts()
        incomingRequest.value = null
        NotificationHelper.showDeviceConnected(context, req.deviceName)
        Toast.makeText(context, "Connected to ${req.deviceName}", Toast.LENGTH_SHORT).show()
    }

    fun rejectIncomingConnection() {
        val req = incomingRequest.value ?: return
        Bridge.resolveConnection(req.ip, false)
        incomingRequest.value = null
    }

    fun fetchRemoteFiles(ip: String, path: String) {
        isLoadingFiles.value = true
        Thread {
            try {
                val jsonString = Bridge.getRemoteFilesJson(ip, "34931", path)
                val jsonObject = JSONObject(jsonString)
                val newCurrentPath = jsonObject.optString("path", "/")
                val newParentPath = jsonObject.optString("parent", "")
                val filesArray: JSONArray? = jsonObject.optJSONArray("files")

                val parsedFiles = mutableListOf<FileInfo>()
                if (filesArray != null) {
                    for (i in 0 until filesArray.length()) {
                        val f = filesArray.getJSONObject(i)
                        parsedFiles.add(
                            FileInfo(
                                name = f.getString("name"),
                                path = f.getString("path"),
                                size = f.optLong("size", 0),
                                isDir = f.getBoolean("isDir"),
                                modTime = f.optString("modTime", "")
                            )
                        )
                    }
                }
                runOnUiThread {
                    currentPath.value = newCurrentPath
                    parentPath.value = newParentPath
                    remoteFiles.value = parsedFiles
                    isLoadingFiles.value = false
                }
            } catch (e: Exception) {
                runOnUiThread {
                    Toast.makeText(context, "Failed to load files: ${e.message}", Toast.LENGTH_SHORT).show()
                    isLoadingFiles.value = false
                }
            }
        }.start()
    }

    fun shareMobileTextWithDesktop(targetIP: String) {
        val clipboardManager = context.getSystemService(Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
        if (!clipboardManager.hasPrimaryClip() || clipboardManager.primaryClip?.getItemAt(0)?.text == null) {
            runOnUiThread { Toast.makeText(context, "Mobile clipboard is empty", Toast.LENGTH_SHORT).show() }
            return
        }
        val text = clipboardManager.primaryClip!!.getItemAt(0).text.toString()
        Thread {
            try {
                Bridge.shareMobileClipboard(targetIP, "34931", text.toByteArray(Charsets.UTF_8), "text/plain")
                runOnUiThread { Toast.makeText(context, "Sent to Device!", Toast.LENGTH_SHORT).show() }
            } catch (e: Exception) {
                runOnUiThread { Toast.makeText(context, "Share failed: ${e.message}", Toast.LENGTH_LONG).show() }
            }
        }.start()
    }

    fun createRemoteFolder(ip: String, currentPath: String, folderName: String) {
        Thread {
            try {
                Bridge.makeDirectory(ip, "34931", currentPath, folderName)
                runOnUiThread {
                    Toast.makeText(context, "Folder created!", Toast.LENGTH_SHORT).show()
                    fetchRemoteFiles(ip, currentPath)
                }
            } catch (e: Exception) {
                runOnUiThread { Toast.makeText(context, "Error: ${e.message}", Toast.LENGTH_SHORT).show() }
            }
        }.start()
    }

    fun uploadFiles(ip: String, path: String, uris: List<Uri>) {
        isLoadingFiles.value = true
        transferManager.uploadFiles(
            ip,
            path,
            uris,
            onComplete = { fetchRemoteFiles(ip, path) },
            onWakeLockChanged = { acquire -> if (acquire) acquireWakeLock() else releaseWakeLock() }
        )
    }

    fun uploadFolder(ip: String, path: String, treeUri: Uri) {
        isLoadingFiles.value = true
        transferManager.uploadFolder(
            ip,
            path,
            treeUri,
            onComplete = { fetchRemoteFiles(ip, path) },
            onError = { isLoadingFiles.value = false },
            onWakeLockChanged = { acquire -> if (acquire) acquireWakeLock() else releaseWakeLock() }
        )
    }

    fun downloadFiles(ip: String, selectedFiles: List<FileInfo>) {
        transferManager.downloadFiles(
            ip,
            selectedFiles,
            onWakeLockChanged = { acquire -> if (acquire) acquireWakeLock() else releaseWakeLock() }
        )
    }

    override fun onDeviceDropped(ip: String?) {
        if (ip == null) return
        runOnUiThread {
            val deviceName = recentDevicesState.value.find { it.ip == ip }?.name
                ?: connectedDevices.value.find { it.ip == ip }?.name
                ?: "Device"
            val wasSelected = activeDeviceIP.value == ip
            if (wasSelected) {
                val droppedCount = activeTransfers.value.size
                activeTransfers.value = emptyMap()
                if (droppedCount > 0) releaseWakeLock(droppedCount)
            }
            removeConnectedDevice(ip)
            refreshDirectShareShortcuts()
            NotificationHelper.showDeviceDisconnected(context, deviceName)
            Toast.makeText(context, "$deviceName disconnected", Toast.LENGTH_SHORT).show()
        }
    }

    override fun onTransferProgress(jsonString: String?) {
        if (jsonString == null) return
        runCatching {
            val obj = JSONObject(jsonString)
            val transfer = ActiveTransfer(
                id = obj.getString("id"),
                filename = obj.optString("filename", "File"),
                total = obj.optLong("total", 0L),
                transferred = obj.optLong("transferred", 0L),
                percent = obj.optInt("percent", 0),
                speedMBps = obj.optDouble("speedMBps", 0.0),
                etaSeconds = obj.optInt("etaSeconds", 0),
                direction = obj.optString("direction", "download")
            )
            runOnUiThread {
                val isNew = !activeTransfers.value.containsKey(transfer.id)
                activeTransfers.value = activeTransfers.value + (transfer.id to transfer)
                if (isNew) acquireWakeLock()
            }
        }
    }

    override fun onTransferComplete(id: String?) {
        if (id == null) return
        runOnUiThread {
            if (activeTransfers.value.containsKey(id)) {
                activeTransfers.value = activeTransfers.value - id
                releaseWakeLock()
            }
        }
    }

    override fun onClipboardDataReceived(data: ByteArray?, contentType: String?) {
        if (data != null && contentType?.startsWith("text/") == true) {
            val text = String(data, Charsets.UTF_8)
            val clipboardManager = context.getSystemService(Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
            runOnUiThread {
                clipboardManager.setPrimaryClip(android.content.ClipData.newPlainText("LANSync", text))
                Toast.makeText(context, "Device text copied!", Toast.LENGTH_SHORT).show()
            }
        }
    }
}
