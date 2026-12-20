// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.view.HapticFeedbackConstants
import android.webkit.WebView
import androidx.core.content.edit
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebMessageCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.codescanner.GmsBarcodeScannerOptions
import com.google.mlkit.vision.codescanner.GmsBarcodeScanning
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject
import java.net.Inet6Address
import java.net.InetAddress
import java.net.UnknownHostException
import java.util.Base64
import java.util.concurrent.Executor
import java.util.concurrent.Executors

/**
 * Native side of `window.palaver` (client/src/android/bridge.ts).
 *
 * Requests `{"id", "method", "args"}` on `palaverNative`, each answered once
 * with `{"id", "result"}` or `{"id", "error"}`. Events go out as
 * `{"event", …}`, screen frames as ArrayBuffers. Registered for the app's own
 * origin only.
 */
class NativeBridge(private val activity: MainActivity) : WebViewCompat.WebMessageListener {
    private val main = Handler(Looper.getMainLooper())

    /** Session and settings, serialized. */
    private val storage: Executor = Executors.newSingleThreadExecutor()

    /** scrypt. */
    private val crypto: Executor = Executors.newSingleThreadExecutor()

    /** Name lookups of the local-network check. */
    private val network: Executor = Executors.newSingleThreadExecutor()

    /** Link preview fetches. */
    private val previews: Executor = Executors.newSingleThreadExecutor()

    private val session = SessionStore(activity)
    private val settings = activity.getSharedPreferences("settings", Context.MODE_PRIVATE)

    /** The page's reply proxy for events; replaced on every reload. */
    private var page: JavaScriptReplyProxy? = null

    /** The call notification as the page last described it; null outside voice. */
    private var call: CallState? = null

    /** Server and channel from a tapped notification, held until the page takes it. */
    private var openChannel: JSONObject? = null

    /** A palaver-join: link opened from outside, held until the page takes it. */
    private var joinLink: String? = null

    init {
        CallEvents.listener = { action -> sendEvent(JSONObject().put("event", "call").put("action", action)) }
        Notifications.actionListener = { action ->
            sendEvent(JSONObject().put("event", "notification").put("action", action))
        }
    }

    /** Detaches the notification listeners. */
    fun close() {
        CallEvents.listener = null
        CallEvents.onProjectionReady = null
        Notifications.actionListener = null
    }

    /** The stored settings (JSON from the renderer), or null. */
    fun storedSettings(): String? = settings.getString(SETTINGS, null)

    /** Tells the page about the back gesture; false if no page listens yet. */
    fun sendBack(): Boolean = sendEvent(JSONObject().put("event", "back"))

    /** A tapped message notification: the page opens that server's channel. */
    fun openChannel(server: String, id: Long) {
        val target = JSONObject().put("server", server).put("channel", id)
        if (!sendEvent(JSONObject(target.toString()).put("event", "openChannel"))) openChannel = target
    }

    /** A sign-in code link (palaver-join:): the page asks, then signs in. */
    fun joinLink(link: String) {
        if (!sendEvent(JSONObject().put("event", "joinLink").put("link", link))) joinLink = link
    }

    /** One screen frame (JPEG) for the page's canvas. */
    fun sendFrame(jpeg: ByteArray) {
        val proxy = page ?: return
        if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_ARRAY_BUFFER)) proxy.postMessage(jpeg)
    }

    /** The app left the screen or came back: the page pauses its camera meanwhile. */
    fun background(hidden: Boolean) {
        sendEvent(JSONObject().put("event", "background").put("hidden", hidden))
    }

    /** Screen sharing ended from outside the page (the system's stop button). */
    fun screenStopped() {
        call = call?.copy(sharing = false)?.also { CallService.show(activity, it) }
        sendEvent(JSONObject().put("event", "screenStopped"))
    }

    private fun sendEvent(event: JSONObject): Boolean {
        val proxy = page ?: return false
        post(proxy, event)
        return true
    }

    override fun onPostMessage(
        view: WebView,
        message: WebMessageCompat,
        sourceOrigin: Uri,
        isMainFrame: Boolean,
        replyProxy: JavaScriptReplyProxy,
    ) {
        if (!isMainFrame) return
        val request = try {
            JSONObject(message.data ?: return)
        } catch (_: JSONException) {
            return
        }
        page = replyProxy
        val id = request.optInt("id")
        val args = request.optJSONArray("args") ?: JSONArray()
        val method = request.optString("method")
        // Frame pacing ack, no reply.
        if (method == "frameDone") {
            activity.screenCapture.frameDone()
            return
        }
        val reply = Reply(id, replyProxy)
        when (method) {
            "loadSession" -> reply.from(storage) { session.load() }
            "saveSession" -> reply.from(storage) { session.save(args.getString(0)) }
            "clearSession" -> reply.from(storage) { session.clear() }
            "sessionStorage" -> reply.from(storage) {
                JSONObject()
                    .put("protection", session.protection)
                    .put("backend", if (session.protection.isEmpty()) "" else SessionStore.BACKEND)
            }
            "loadSettings" -> reply.from(storage) { storedSettings() }
            "saveSettings" -> {
                val json = args.getString(0)
                activity.applyTheme(themeOf(json))
                activity.applyFontScale(followsFontScale(json))
                reply.from(storage) { settings.edit { putString(SETTINGS, json) } }
            }
            "scrypt" -> {
                val password = args.getString(0)
                val salt = Base64.getDecoder().decode(args.getString(1))
                reply.from(crypto) { Base64.getEncoder().encodeToString(MasterKey.derive(password, salt)) }
            }
            "copyText" -> reply.now { activity.copyText(args.getString(0)) }
            "saveTextFile" -> activity.dialogs.saveTextFile(args.getString(0), args.getString(1)) { reply.ok(it) }
            "saveFile" ->
                activity.dialogs.saveFile(args.getString(0), Base64.getDecoder().decode(args.getString(1))) { reply.ok(it) }
            "openExternal" -> reply.now { activity.openExternal(args.getString(0)) }
            "idleSeconds" -> reply.now { activity.idleSeconds() }
            "focusWindow" -> reply.ok(null)
            "longPress" -> reply.now { view.performHapticFeedback(HapticFeedbackConstants.LONG_PRESS) }
            "localNetwork" -> reply.from(network) { localNetwork(args.getJSONArray(0)) }
            "scanQrCode" -> scanQrCode(reply)
            "fetchPage" -> reply.from(previews) { LinkFetcher.page(args.getString(0)) }
            "fetchImage" -> reply.from(previews) { LinkFetcher.image(args.getString(0)) }
            "requestLocalNetwork" ->
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.CINNAMON_BUN) {
                    activity.dialogs.ask(Manifest.permission.ACCESS_LOCAL_NETWORK) { reply.ok(it) }
                } else {
                    reply.ok(true)
                }
            "requestNotifications" ->
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    activity.dialogs.ask(Manifest.permission.POST_NOTIFICATIONS) { reply.ok(it) }
                } else {
                    reply.ok(true)
                }
            "callState" -> reply.now { callState(args.optJSONObject(0)) }
            "notify" -> reply.now {
                val actions = args.optJSONObject(4)?.let {
                    Notifications.Actions(
                        reply = it.getString("reply"),
                        replyHint = it.getString("replyHint"),
                        read = if (it.isNull("read")) null else it.getString("read"),
                    )
                }
                Notifications.message(
                    activity,
                    args.getString(0),
                    args.getLong(1),
                    args.getString(2),
                    args.getString(3),
                    actions,
                )
            }
            "clearNotification" -> reply.now { Notifications.clear(activity, args.getString(0), args.getLong(1)) }
            "takeOpenChannel" -> reply.now { openChannel.also { openChannel = null } }
            "takeJoinLink" -> reply.now { joinLink.also { joinLink = null } }
            "startScreenCapture" -> startScreenCapture(reply, args.optInt(0, 1280), args.optInt(1, 15))
            "stopScreenCapture" -> reply.now {
                activity.screenCapture.stop(notify = false)
                call = call?.copy(sharing = false)?.also { CallService.show(activity, it) }
            }
            // No source picker: the consent dialog picks (startScreenCapture).
            "listScreenSources" -> reply.ok(JSONArray())
            "selectScreenSource" -> reply.ok(null)
            "backUnhandled" -> reply.now { activity.moveTaskToBack(true) }
            "fullscreenOrientation" -> reply.now { activity.fullscreen.landscape = args.getString(0) == "landscape" }
            else -> reply.fail("unknown method")
        }
    }

    /**
     * Scans a QR code with Google's code scanner (Play services, no camera permission): the text, or null if
     * cancelled. Signs in another device (client/src/renderer/lib/device-link.ts).
     */
    private fun scanQrCode(reply: Reply) {
        val options = GmsBarcodeScannerOptions.Builder()
            .setBarcodeFormats(Barcode.FORMAT_QR_CODE)
            .enableAutoZoom()
            .build()
        // A scanner that cannot start answers with an error instead of taking the app down.
        val scan = try {
            GmsBarcodeScanning.getClient(activity, options).startScan()
        } catch (e: RuntimeException) {
            reply.fail(e.toString())
            return
        }
        scan
            .addOnSuccessListener { reply.ok(it.rawValue) }
            .addOnCanceledListener { reply.ok(null) }
            .addOnFailureListener { reply.fail(it.toString()) }
    }

    /** Shows or updates the call notification; null: left the voice channel. */
    private fun callState(json: JSONObject?) {
        if (json == null) {
            call = null
            activity.screenCapture.stop(notify = false)
            activity.keepPageRunning(false)
            CallService.hide(activity)
            return
        }
        val next = CallState(
            title = json.getString("title"),
            text = json.getString("text"),
            muteLabel = if (json.isNull("muteLabel")) null else json.getString("muteLabel"),
            leaveLabel = json.getString("leaveLabel"),
            sharing = activity.screenCapture.active,
            since = json.optLong("since", System.currentTimeMillis()),
            share = json.optJSONObject("share")?.let {
                ShareNotice(it.getString("title"), it.getString("text"), it.getString("stopLabel"))
            },
        )
        call = next
        activity.keepPageRunning(true)
        CallService.show(activity, next)
    }

    /**
     * Consent dialog, then foreground service in media projection type, then
     * capture (order required on Android 14+). Replies the picture's size or null.
     */
    private fun startScreenCapture(reply: Reply, maxSide: Int, fps: Int) {
        val current = call
        if (current == null) {
            reply.ok(null)
            return
        }
        activity.dialogs.askScreenCapture(activity.screenCapture.consentIntent()) { resultCode, data ->
            if (data == null) {
                reply.ok(null)
                return@askScreenCapture
            }
            CallEvents.onProjectionReady = {
                activity.screenCapture.start(resultCode, data, maxSide, fps)
                val size = activity.screenCapture.size
                if (size == null) {
                    // No projection: call notification without sharing.
                    call = current.also { CallService.show(activity, it) }
                }
                reply.ok(size?.let { (w, h) -> JSONObject().put("width", w).put("height", h) })
            }
            val sharing = current.copy(sharing = true)
            call = sharing
            CallService.show(activity, sharing)
        }
    }

    /**
     * Android 17 local-network permission for these hosts: "notNeeded",
     * "granted" or "ask". Local: loopback, private, link-local, unique local.
     */
    private fun localNetwork(hosts: JSONArray): String {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.CINNAMON_BUN) return "notNeeded"
        val local = (0 until hosts.length()).any { isLocal(hosts.getString(it)) }
        return when {
            !local -> "notNeeded"
            activity.checkSelfPermission(Manifest.permission.ACCESS_LOCAL_NETWORK) ==
                PackageManager.PERMISSION_GRANTED -> "granted"
            else -> "ask"
        }
    }

    private fun isLocal(host: String): Boolean =
        try {
            InetAddress.getAllByName(host).any { a ->
                a.isLoopbackAddress || a.isSiteLocalAddress || a.isLinkLocalAddress ||
                    (a is Inet6Address && (a.address[0].toInt() and 0xFE) == 0xFC)
            }
        } catch (_: UnknownHostException) {
            false
        }

    private inner class Reply(private val id: Int, private val proxy: JavaScriptReplyProxy) {
        fun ok(result: Any?) = send(JSONObject().put("id", id).put("result", result ?: JSONObject.NULL))

        fun fail(error: String) = send(JSONObject().put("id", id).put("error", error))

        /** Runs on the main thread, where this is called from. */
        fun now(work: () -> Any?) {
            try {
                ok(work().takeUnless { it == Unit })
            } catch (e: Exception) {
                fail(e.toString())
            }
        }

        fun from(executor: Executor, work: () -> Any?) {
            executor.execute {
                val outcome = try {
                    Result.success(work().takeUnless { it == Unit })
                } catch (e: Exception) {
                    Result.failure(e)
                }
                main.post { outcome.fold(::ok) { fail(it.toString()) } }
            }
        }

        private fun send(message: JSONObject) = post(proxy, message)
    }

    /** Feature check for lint; MainActivity only attaches the bridge where it exists. */
    private fun post(proxy: JavaScriptReplyProxy, message: JSONObject) {
        if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) {
            proxy.postMessage(message.toString())
        }
    }

    companion object {
        private const val SETTINGS = "json"

        /** Setting `followFontScale`, default true. */
        fun followsFontScale(settingsJson: String?): Boolean =
            try {
                JSONObject(settingsJson ?: "{}").optBoolean("followFontScale", true)
            } catch (_: JSONException) {
                true
            }

        /** Setting `theme`, default "system". */
        fun themeOf(settingsJson: String?): String =
            try {
                JSONObject(settingsJson ?: "{}").optString("theme", "system")
            } catch (_: JSONException) {
                "system"
            }
    }
}
