package com.xrontrix.lansync

import android.app.Service
import android.content.Intent
import android.os.IBinder
import android.os.PowerManager
import com.xrontrix.lansync.network.NotificationHelper

class LANSyncService : Service() {

    private var wakeLock: PowerManager.WakeLock? = null

    override fun onCreate() {
        super.onCreate()
        NotificationHelper.ensureChannels(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        // 1. Acquire a WakeLock to keep the CPU running when the screen is off
        val powerManager = getSystemService(POWER_SERVICE) as PowerManager
        wakeLock = powerManager.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "LANSync::BackgroundSyncLock")
        wakeLock?.acquire(30 * 60 * 1000L /* 30 minutes */)

        // 2. Build & post the persistent Foreground Notification with the LANSync icon
        startForeground(
            NotificationHelper.SERVICE_NOTIFICATION_ID,
            NotificationHelper.buildServiceNotification(this)
        )

        // START_STICKY tells the OS to restart this service if it gets killed for memory
        return START_STICKY
    }

    override fun onDestroy() {
        super.onDestroy()
        // Release the WakeLock so the phone can sleep again
        wakeLock?.let {
            if (it.isHeld) it.release()
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null
}
