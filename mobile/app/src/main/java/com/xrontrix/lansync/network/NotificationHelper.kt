package com.xrontrix.lansync.network

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import com.xrontrix.lansync.MainActivity
import com.xrontrix.lansync.R

object NotificationHelper {
    const val CHANNEL_SERVICE = "LANSyncConnectionChannel"
    const val CHANNEL_EVENTS = "lansync_events_channel"
    const val CHANNEL_UPLOAD = "upload_channel"
    const val CHANNEL_DOWNLOAD = "download_channel"

    const val SERVICE_NOTIFICATION_ID = 1
    private const val CONNECTION_NOTIFICATION_ID = 1002

    fun ensureChannels(context: Context) {
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        manager.createNotificationChannels(
            listOf(
                NotificationChannel(
                    CHANNEL_SERVICE,
                    "LANSync Background Service",
                    NotificationManager.IMPORTANCE_LOW
                ),
                NotificationChannel(
                    CHANNEL_EVENTS,
                    "Device Connections & Alerts",
                    NotificationManager.IMPORTANCE_DEFAULT
                ),
                NotificationChannel(
                    CHANNEL_UPLOAD,
                    "File Uploads",
                    NotificationManager.IMPORTANCE_LOW
                ),
                NotificationChannel(
                    CHANNEL_DOWNLOAD,
                    "File Downloads",
                    NotificationManager.IMPORTANCE_LOW
                )
            )
        )
    }

    private fun openAppIntent(context: Context): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(context, 0, intent, PendingIntent.FLAG_IMMUTABLE)
    }

    fun buildServiceNotification(context: Context): Notification {
        ensureChannels(context)
        return NotificationCompat.Builder(context, CHANNEL_SERVICE)
            .setSmallIcon(R.drawable.ic_notification_lansync)
            .setContentTitle("LANSync is Active")
            .setContentText("File sharing is running in the background")
            .setContentIntent(openAppIntent(context))
            .setOngoing(true)
            .build()
    }

    fun showDeviceConnected(context: Context, deviceName: String) {
        ensureChannels(context)
        val notification = NotificationCompat.Builder(context, CHANNEL_EVENTS)
            .setSmallIcon(R.drawable.connect)
            .setContentTitle("Device Connected")
            .setContentText("Connected to $deviceName")
            .setContentIntent(openAppIntent(context))
            .setAutoCancel(true)
            .build()
        context.getSystemService(NotificationManager::class.java)
            ?.notify(CONNECTION_NOTIFICATION_ID, notification)
    }

    fun showDeviceDisconnected(context: Context, deviceName: String) {
        ensureChannels(context)
        val notification = NotificationCompat.Builder(context, CHANNEL_EVENTS)
            .setSmallIcon(R.drawable.ic_notification_lansync)
            .setContentTitle("Device Disconnected")
            .setContentText("$deviceName disconnected")
            .setContentIntent(openAppIntent(context))
            .setAutoCancel(true)
            .build()
        context.getSystemService(NotificationManager::class.java)
            ?.notify(CONNECTION_NOTIFICATION_ID, notification)
    }

    fun buildUploadProgress(
        context: Context,
        fileName: String,
        cancelAction: NotificationCompat.Action
    ): NotificationCompat.Builder {
        ensureChannels(context)
        return NotificationCompat.Builder(context, CHANNEL_UPLOAD)
            .setSmallIcon(android.R.drawable.stat_sys_upload)
            .setContentTitle("Uploading $fileName")
            .setContentText("Uploading in progress...")
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setProgress(0, 0, true)
            .addAction(cancelAction)
    }

    fun markUploadComplete(builder: NotificationCompat.Builder, fileName: String) {
        builder.setSmallIcon(android.R.drawable.stat_sys_upload_done)
            .setContentTitle("Upload Complete")
            .setContentText(fileName)
            .clearActions()
            .setProgress(0, 0, false)
            .setOngoing(false)
            .setAutoCancel(true)
    }

    fun markUploadCancelled(builder: NotificationCompat.Builder, fileName: String) {
        builder.setSmallIcon(R.drawable.close)
            .setContentTitle("Upload Cancelled")
            .setContentText(fileName)
            .clearActions()
            .setProgress(0, 0, false)
            .setOngoing(false)
            .setAutoCancel(true)
    }

    fun markUploadFailed(builder: NotificationCompat.Builder, fileName: String, reason: String? = null) {
        builder.setSmallIcon(android.R.drawable.stat_notify_error)
            .setContentTitle("Upload Failed")
            .setContentText(if (reason.isNullOrBlank()) fileName else "$fileName: $reason")
            .clearActions()
            .setProgress(0, 0, false)
            .setOngoing(false)
            .setAutoCancel(true)
    }

    fun buildDownloadProgress(
        context: Context,
        fileName: String,
        cancelAction: NotificationCompat.Action
    ): NotificationCompat.Builder {
        ensureChannels(context)
        return NotificationCompat.Builder(context, CHANNEL_DOWNLOAD)
            .setSmallIcon(android.R.drawable.stat_sys_download)
            .setContentTitle("Downloading $fileName")
            .setContentText("Connecting...")
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setProgress(100, 0, true)
            .addAction(cancelAction)
    }

    fun markDownloadComplete(builder: NotificationCompat.Builder, fileName: String) {
        builder.setSmallIcon(android.R.drawable.stat_sys_download_done)
            .setContentTitle("Download Complete")
            .setContentText(fileName)
            .clearActions()
            .setProgress(0, 0, false)
            .setOngoing(false)
            .setAutoCancel(true)
    }

    fun markDownloadCancelled(builder: NotificationCompat.Builder, fileName: String) {
        builder.setSmallIcon(R.drawable.close)
            .setContentTitle("Download Cancelled")
            .setContentText(fileName)
            .clearActions()
            .setProgress(0, 0, false)
            .setOngoing(false)
            .setAutoCancel(true)
    }

    fun markDownloadFailed(builder: NotificationCompat.Builder, fileName: String, reason: String? = null) {
        builder.setSmallIcon(android.R.drawable.stat_notify_error)
            .setContentTitle("Download Failed")
            .setContentText(if (reason.isNullOrBlank()) fileName else "$fileName: $reason")
            .clearActions()
            .setProgress(0, 0, false)
            .setOngoing(false)
            .setAutoCancel(true)
    }
}
