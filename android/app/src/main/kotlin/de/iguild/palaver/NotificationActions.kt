// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.widget.Toast
import androidx.core.app.RemoteInput
import org.json.JSONObject

/**
 * Buttons of a message notification (#55): inline reply or mark as read,
 * handed to the page. The notification is cleared only once the page took the
 * action; otherwise it stays (re-posted, which ends the reply spinner) and a
 * toast says that nothing was sent.
 */
class NotificationActions : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val channel = intent.getLongExtra(EXTRA_CHANNEL, -1)
        val server = intent.getStringExtra(EXTRA_SERVER)
        if (channel < 0 || server == null) return
        val action = JSONObject().put("server", server).put("channel", channel)
        val delivered = if (intent.action == ACTION_REPLY) {
            val text = RemoteInput.getResultsFromIntent(intent)?.getCharSequence(EXTRA_TEXT)?.toString()
            // An empty reply sends nothing; there is nothing to lose either.
            text.isNullOrBlank() ||
                Notifications.actionListener?.invoke(action.put("kind", "reply").put("text", text)) == true
        } else {
            Notifications.actionListener?.invoke(action.put("kind", "read")) == true
        }
        if (delivered) {
            Notifications.clear(context, server, channel)
        } else {
            Notifications.keep(context, server, channel)
            Toast.makeText(context, R.string.notification_action_failed, Toast.LENGTH_LONG).show()
        }
    }

    companion object {
        const val EXTRA_TEXT = "text"
        private const val EXTRA_CHANNEL = "channel"
        private const val EXTRA_SERVER = "server"
        private const val ACTION_REPLY = "de.iguild.palaver.REPLY"
        private const val ACTION_READ = "de.iguild.palaver.READ"

        /** The button's intent; mutable for a reply (RemoteInput). */
        fun intent(context: Context, server: String, channelId: Long, reply: Boolean): PendingIntent {
            val intent = Intent(context, NotificationActions::class.java)
                .setAction(if (reply) ACTION_REPLY else ACTION_READ)
                .setData(Notifications.target(server, channelId))
                .putExtra(EXTRA_SERVER, server)
                .putExtra(EXTRA_CHANNEL, channelId)
            val flags = PendingIntent.FLAG_UPDATE_CURRENT or
                if (reply) PendingIntent.FLAG_MUTABLE else PendingIntent.FLAG_IMMUTABLE
            // One request code per server, channel and button.
            val code = Notifications.code(server, channelId) * 2 + if (reply) 0 else 1
            return PendingIntent.getBroadcast(context, code, intent, flags)
        }
    }
}
