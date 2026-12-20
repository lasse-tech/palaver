// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.Manifest
import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat

/** Content of the ongoing call notification, texts from the page (bridge.ts callState). */
data class CallState(
    val title: String,
    val text: String,
    /** Label of the mute button; null if the user may not speak. */
    val muteLabel: String?,
    val leaveLabel: String,
    val sharing: Boolean,
    /** When the call started (epoch ms): the notification's clock counts from there. */
    val since: Long,
    /** The screen-share notification while sharing; null: none. */
    val share: ShareNotice?,
)

/** Separate notification while the screen is shared, with a stop button. */
data class ShareNotice(val title: String, val text: String, val stopLabel: String)

/**
 * Foreground service with the ongoing call notification (channel, mute,
 * leave) while in a voice channel (#16) or sharing the screen (#15).
 * First start from the foreground activity, later states via startService.
 */
class CallService : Service() {
    /** Whether the last state was sharing the screen. */
    private var sharing = false

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_MUTE -> CallEvents.send("mute")
            ACTION_LEAVE -> if (!CallEvents.send("leave")) stop()
            ACTION_STOP_SHARE -> CallEvents.send("stopShare")
            ACTION_STOP -> stop()
            ACTION_SHOW -> {
                val state = stateOf(intent)
                if (state == null) stop() else update(state)
            }
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        running = false
        super.onDestroy()
    }

    /** Swiped away from recent apps: stops the service. */
    override fun onTaskRemoved(rootIntent: Intent?) {
        stop()
        super.onTaskRemoved(rootIntent)
    }

    /** Shows the new state via startForeground (also when running, never notify()). */
    private fun update(state: CallState) {
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification(state), typesFor(state))
        showShare(state)
        val sharingStarted = state.sharing && !sharing
        sharing = state.sharing
        if (sharingStarted) CallEvents.projectionReady()
    }

    private fun stop() {
        sharing = false
        running = false
        NotificationManagerCompat.from(this).cancel(SHARE_NOTIFICATION_ID)
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    /** Microphone if granted, else media playback; plus media projection while sharing. */
    private fun typesFor(state: CallState): Int {
        // No microphone type before Android 11, no types before 10.
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
            return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && state.sharing) {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION
            } else {
                0
            }
        }
        val mic = ContextCompat.checkSelfPermission(this, Manifest.permission.RECORD_AUDIO) ==
            PackageManager.PERMISSION_GRANTED
        var t = if (mic) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE
        } else {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
        }
        if (state.sharing) t = t or ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION
        return t
    }

    private fun notification(state: CallState): Notification {
        val open = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val builder = NotificationCompat.Builder(this, Notifications.CALL)
            .setSmallIcon(R.drawable.ic_stat_call)
            .setColor(ContextCompat.getColor(this, R.color.brass))
            .setContentTitle(state.title)
            .setContentText(state.text)
            .setContentIntent(open)
            // Call duration in the header.
            .setWhen(state.since)
            .setShowWhen(true)
            .setUsesChronometer(true)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setCategory(NotificationCompat.CATEGORY_CALL)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
        state.muteLabel?.let { builder.addAction(0, it, action(ACTION_MUTE, 1)) }
        builder.addAction(0, state.leaveLabel, action(ACTION_LEAVE, 2))
        return builder.build()
    }

    /** Posts or removes the screen share notification; needs the notification permission. */
    private fun showShare(state: CallState) {
        val manager = NotificationManagerCompat.from(this)
        val share = state.share
        if (share == null || !state.sharing || !Notifications.allowed(this)) {
            manager.cancel(SHARE_NOTIFICATION_ID)
            return
        }
        val open = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val notification = NotificationCompat.Builder(this, Notifications.CALL)
            .setSmallIcon(R.drawable.ic_stat_screen_share)
            .setColor(ContextCompat.getColor(this, R.color.brass))
            .setContentTitle(share.title)
            .setContentText(share.text)
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setCategory(NotificationCompat.CATEGORY_CALL)
            .addAction(0, share.stopLabel, action(ACTION_STOP_SHARE, 3))
            .build()
        try {
            manager.notify(SHARE_NOTIFICATION_ID, notification)
        } catch (_: SecurityException) {
            // Permission withdrawn meanwhile.
        }
    }

    private fun action(name: String, code: Int): PendingIntent =
        PendingIntent.getService(
            this,
            code,
            Intent(this, CallService::class.java).setAction(name),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )

    companion object {
        private const val NOTIFICATION_ID = 1
        private const val SHARE_NOTIFICATION_ID = 2
        private const val ACTION_SHOW = "de.iguild.palaver.SHOW"
        private const val ACTION_STOP = "de.iguild.palaver.STOP"
        private const val ACTION_MUTE = "de.iguild.palaver.MUTE"
        private const val ACTION_LEAVE = "de.iguild.palaver.LEAVE"
        private const val ACTION_STOP_SHARE = "de.iguild.palaver.STOP_SHARE"

        private const val EXTRA_TITLE = "title"
        private const val EXTRA_TEXT = "text"
        private const val EXTRA_MUTE = "mute"
        private const val EXTRA_LEAVE = "leave"
        private const val EXTRA_SHARING = "sharing"
        private const val EXTRA_SINCE = "since"
        private const val EXTRA_SHARE_TITLE = "shareTitle"
        private const val EXTRA_SHARE_TEXT = "shareText"
        private const val EXTRA_SHARE_STOP = "shareStop"

        /** Started and not stopped since; main thread only. */
        private var running = false

        /** Starts or updates the service; the first call must come from the foreground. */
        fun show(context: Context, state: CallState) {
            val intent = Intent(context, CallService::class.java)
                .setAction(ACTION_SHOW)
                .putExtra(EXTRA_TITLE, state.title)
                .putExtra(EXTRA_TEXT, state.text)
                .putExtra(EXTRA_MUTE, state.muteLabel)
                .putExtra(EXTRA_LEAVE, state.leaveLabel)
                .putExtra(EXTRA_SHARING, state.sharing)
                .putExtra(EXTRA_SINCE, state.since)
                .putExtra(EXTRA_SHARE_TITLE, state.share?.title)
                .putExtra(EXTRA_SHARE_TEXT, state.share?.text)
                .putExtra(EXTRA_SHARE_STOP, state.share?.stopLabel)
            if (running) {
                context.startService(intent)
            } else {
                running = true
                ContextCompat.startForegroundService(context, intent)
            }
        }

        fun hide(context: Context) {
            if (running) context.startService(Intent(context, CallService::class.java).setAction(ACTION_STOP))
        }

        private fun stateOf(intent: Intent): CallState? {
            val title = intent.getStringExtra(EXTRA_TITLE) ?: return null
            return CallState(
                title = title,
                text = intent.getStringExtra(EXTRA_TEXT) ?: "",
                muteLabel = intent.getStringExtra(EXTRA_MUTE),
                leaveLabel = intent.getStringExtra(EXTRA_LEAVE) ?: return null,
                sharing = intent.getBooleanExtra(EXTRA_SHARING, false),
                since = intent.getLongExtra(EXTRA_SINCE, System.currentTimeMillis()),
                share = shareOf(intent),
            )
        }

        private fun shareOf(intent: Intent): ShareNotice? {
            val title = intent.getStringExtra(EXTRA_SHARE_TITLE) ?: return null
            return ShareNotice(
                title = title,
                text = intent.getStringExtra(EXTRA_SHARE_TEXT) ?: "",
                stopLabel = intent.getStringExtra(EXTRA_SHARE_STOP) ?: return null,
            )
        }
    }
}

/** Notification buttons and service state to the page; set by [NativeBridge], main thread only. */
object CallEvents {
    /** Sends "mute", "leave" or "stopShare" to the page; false if none listens. */
    var listener: ((String) -> Boolean)? = null

    /** Called once the service runs with the media projection type. */
    var onProjectionReady: (() -> Unit)? = null

    fun send(action: String): Boolean = listener?.invoke(action) ?: false

    fun projectionReady() {
        val ready = onProjectionReady ?: return
        onProjectionReady = null
        ready()
    }
}
