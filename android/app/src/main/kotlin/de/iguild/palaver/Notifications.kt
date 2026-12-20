// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.Manifest
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.RemoteInput
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import android.util.Base64
import org.json.JSONObject
import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * Notification channels and message notifications (#16). Title and text come
 * from the page; a tap opens the app in that channel.
 */
object Notifications {
    const val CALL = "call"
    const val MESSAGES = "messages"

    /** Extras of the activity intent: the server and text channel to open. */
    const val EXTRA_CHANNEL = "de.iguild.palaver.CHANNEL"
    const val EXTRA_SERVER = "de.iguild.palaver.SERVER"

    /**
     * HMAC of server and channel under an app-private secret. MainActivity is
     * exported, so only intents carrying this (built by [message]) may steer it.
     */
    const val EXTRA_SIGNATURE = "de.iguild.palaver.SIGNATURE"

    private const val PREFS = "notifications"
    private const val SECRET = "intent-secret"

    private fun secret(context: Context): ByteArray {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.getString(SECRET, null)?.let { return Base64.decode(it, Base64.NO_WRAP) }
        val fresh = ByteArray(32).also { SecureRandom().nextBytes(it) }
        prefs.edit { putString(SECRET, Base64.encodeToString(fresh, Base64.NO_WRAP)) }
        return fresh
    }

    /** The signature for a notification target. */
    fun sign(context: Context, server: String, channelId: Long): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(secret(context), "HmacSHA256"))
        return Base64.encodeToString(mac.doFinal("$server#$channelId".toByteArray()), Base64.NO_WRAP)
    }

    /** Whether the intent's target was signed by us. */
    fun verified(context: Context, server: String, channelId: Long, signature: String?): Boolean =
        signature != null &&
            MessageDigest.isEqual(sign(context, server, channelId).toByteArray(), signature.toByteArray())

    /** Request code and notification id of a channel; channel ids repeat across servers (#135). May collide. */
    fun code(server: String, channelId: Long): Int = "$server#$channelId".hashCode()

    /**
     * The target as intent data. Android tells PendingIntents apart by request
     * code and Intent.filterEquals, never by extras: with [code] alone, two
     * targets whose hashes collide would share one, and the later notification
     * would rewrite the earlier one's server and channel.
     */
    fun target(server: String, channelId: Long): Uri =
        Uri.Builder().scheme("palaver-notification").opaquePart("$server#$channelId").build()

    fun createChannels(context: Context) {
        val manager = NotificationManagerCompat.from(context)
        manager.createNotificationChannel(
            NotificationChannelCompat.Builder(CALL, NotificationManagerCompat.IMPORTANCE_LOW)
                .setName(context.getString(R.string.channel_call))
                .setDescription(context.getString(R.string.channel_call_description))
                .setShowBadge(false)
                .build(),
        )
        manager.createNotificationChannel(
            NotificationChannelCompat.Builder(MESSAGES, NotificationManagerCompat.IMPORTANCE_HIGH)
                .setName(context.getString(R.string.channel_messages))
                .setDescription(context.getString(R.string.channel_messages_description))
                .build(),
        )
    }

    /** Whether notifications may be posted (runtime permission on Android 13+). */
    fun allowed(context: Context): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) ==
            PackageManager.PERMISSION_GRANTED

    /** Button labels of a message notification, from the page. */
    data class Actions(val reply: String, val replyHint: String, val read: String?)

    /** Sends a pressed button (reply with text, or read) to the page; false if none listens. */
    var actionListener: ((JSONObject) -> Boolean)? = null

    /** A new message, or waiting accounts (channel 0); one notification per channel, the newest replaces the one before. */
    fun message(context: Context, server: String, channelId: Long, title: String, body: String, actions: Actions?) {
        // Inline check for lint (MissingPermission).
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            return
        }
        val open = PendingIntent.getActivity(
            context,
            code(server, channelId),
            Intent(context, MainActivity::class.java)
                .setData(target(server, channelId))
                .putExtra(EXTRA_SERVER, server)
                .putExtra(EXTRA_CHANNEL, channelId)
                .putExtra(EXTRA_SIGNATURE, sign(context, server, channelId)),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val builder = NotificationCompat.Builder(context, MESSAGES)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(ContextCompat.getColor(context, R.color.brass))
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setContentIntent(open)
            .setAutoCancel(true)
            .setShowWhen(true)
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
        if (actions != null) {
            val input = RemoteInput.Builder(NotificationActions.EXTRA_TEXT).setLabel(actions.replyHint).build()
            builder.addAction(
                NotificationCompat.Action.Builder(0, actions.reply, NotificationActions.intent(context, server, channelId, reply = true))
                    .addRemoteInput(input)
                    .setAllowGeneratedReplies(false)
                    .setSemanticAction(NotificationCompat.Action.SEMANTIC_ACTION_REPLY)
                    .setShowsUserInterface(false)
                    .build(),
            )
            actions.read?.let {
                builder.addAction(
                    NotificationCompat.Action.Builder(0, it, NotificationActions.intent(context, server, channelId, reply = false))
                        .setSemanticAction(NotificationCompat.Action.SEMANTIC_ACTION_MARK_AS_READ)
                        .setShowsUserInterface(false)
                        .build(),
                )
            }
        }
        NotificationManagerCompat.from(context).notify(tag(server), code(server, channelId), builder.build())
    }

    /**
     * Re-posts a channel's notification unchanged. After an inline reply the
     * system shows a spinner until the notification is updated; this ends it
     * and keeps the message visible when the reply could not be delivered.
     */
    fun keep(context: Context, server: String, channelId: Long) {
        // Inline check for lint (MissingPermission).
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            return
        }
        val id = code(server, channelId)
        val active = context.getSystemService(NotificationManager::class.java).activeNotifications
            .firstOrNull { it.id == id && it.tag == tag(server) } ?: return
        NotificationManagerCompat.from(context).notify(tag(server), id, active.notification)
    }

    /** Removes a channel's notification. */
    fun clear(context: Context, server: String, channelId: Long) {
        NotificationManagerCompat.from(context).cancel(tag(server), code(server, channelId))
    }

    private fun tag(server: String) = "channel|$server"
}
