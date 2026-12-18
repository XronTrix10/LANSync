package com.xrontrix.lansync.data

import android.content.Context
import android.content.Intent
import androidx.core.content.pm.ShortcutInfoCompat
import androidx.core.content.pm.ShortcutManagerCompat
import androidx.core.graphics.drawable.IconCompat
import com.xrontrix.lansync.MainActivity
import com.xrontrix.lansync.R

object DirectShareHelper {
    const val SHARE_CATEGORY = "com.xrontrix.lansync.category.DIRECT_SHARE"
    private const val SHORTCUT_PREFIX = "device_"

    fun shortcutIdForIp(ip: String): String = "$SHORTCUT_PREFIX$ip"

    fun ipFromShortcutId(shortcutId: String?): String? {
        if (shortcutId == null || !shortcutId.startsWith(SHORTCUT_PREFIX)) return null
        return shortcutId.removePrefix(SHORTCUT_PREFIX).ifBlank { null }
    }

    /**
     * Publishes dynamic Direct Share shortcuts for active and recent LANSync devices
     * so users can tap a specific device directly from the Android Share Sheet.
     */
    fun updateShortcuts(context: Context, activeIp: String?, recentDevices: List<RecentDevice>) {
        runCatching {
            val ordered = buildList {
                if (activeIp != null) {
                    val active = recentDevices.find { it.ip == activeIp }
                        ?: RecentDevice(ip = activeIp, name = "Connected Device")
                    add(active)
                }
                addAll(recentDevices.filter { it.ip != activeIp })
            }.take(4)

            val shortcuts = ordered.map { device ->
                val iconRes = when (device.os.lowercase()) {
                    "android", "ios" -> R.drawable.mobile
                    else -> R.drawable.outlined_computer
                }
                val intent = Intent(context, MainActivity::class.java).apply {
                    action = Intent.ACTION_VIEW
                }

                ShortcutInfoCompat.Builder(context, shortcutIdForIp(device.ip))
                    .setShortLabel(device.name.ifBlank { device.ip })
                    .setLongLabel("${device.name.ifBlank { device.ip }} (${device.ip})")
                    .setIcon(IconCompat.createWithResource(context, iconRes))
                    .setCategories(setOf(SHARE_CATEGORY))
                    .setLongLived(true)
                    .setIntent(intent)
                    .build()
            }

            ShortcutManagerCompat.setDynamicShortcuts(context, shortcuts)
        }
    }
}
