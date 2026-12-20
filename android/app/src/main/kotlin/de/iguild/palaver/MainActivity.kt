// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.os.LocaleList
import android.os.PersistableBundle
import android.os.SystemClock
import android.view.Gravity
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.core.net.toUri
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import kotlin.math.roundToInt
import org.json.JSONArray
import org.json.JSONObject

/**
 * The web UI (client/src/renderer) in a WebView, served from the APK's assets
 * under the app's own https origin; `window.palaver` comes from the bridge
 * script (client/src/android) and [NativeBridge].
 */
class MainActivity : ComponentActivity() {
    private lateinit var root: FrameLayout
    private var webView: CallWebView? = null
    private lateinit var bridge: NativeBridge

    private var lastInteraction = SystemClock.elapsedRealtime()
    private var themeSetting = "system"

    val dialogs = SystemDialogs(this)
    val fullscreen = StreamFullscreen(this)

    /** Screen sharing (#15); frames and its end go to the page. */
    val screenCapture: ScreenCapture by lazy {
        ScreenCapture(this, onFrame = { bridge.sendFrame(it) }, onStopped = { bridge.screenStopped() })
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        root = FrameLayout(this)
        setContentView(root)
        // Pads the page clear of system bars, display cutout and keyboard.
        ViewCompat.setOnApplyWindowInsetsListener(root) { view, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or
                    WindowInsetsCompat.Type.displayCutout() or
                    WindowInsetsCompat.Type.ime(),
            )
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }

        bridge = NativeBridge(this)
        applyTheme(NativeBridge.themeOf(bridge.storedSettings()))
        Notifications.createChannels(this)
        openChannelOf(intent)
        joinLinkOf(intent)

        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER) ||
            !WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)
        ) {
            root.addView(
                TextView(this).apply {
                    setText(R.string.webview_outdated)
                    gravity = Gravity.CENTER
                    setPadding(48, 48, 48, 48)
                },
            )
            return
        }
        root.addView(createWebView())
        applyFontScale(NativeBridge.followsFontScale(bridge.storedSettings()))

        onBackPressedDispatcher.addCallback(
            this,
            object : OnBackPressedCallback(true) {
                // Order: leave fullscreen, else the page; unhandled by the page: to background.
                override fun handleOnBackPressed() {
                    if (fullscreen.exit()) return
                    if (!bridge.sendBack()) moveTaskToBack(true)
                }
            },
        )
    }

    // Lint SetJavaScriptEnabled kept (#19, docs/android.md). Instead: a WebView without JavaScript.
    // Not possible here: the UI is the Svelte app; the WebView loads only the bundled files via
    // WebViewAssetLoader, opens other links outside the app, and the bridge takes that origin only.
    @SuppressLint("SetJavaScriptEnabled")
    private fun enableJavaScript(settings: WebSettings) {
        settings.javaScriptEnabled = true
    }

    private fun createWebView(): WebView {
        val assets = WebViewAssetLoader.AssetsPathHandler(this)
        val loader = WebViewAssetLoader.Builder()
            .addPathHandler("/") { path -> assets.handle("www/$path") }
            .build()

        if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0) {
            WebView.setWebContentsDebuggingEnabled(true)
        }
        val view = CallWebView(this)
        view.setBackgroundColor(Color.TRANSPARENT)
        enableJavaScript(view.settings)
        view.settings.apply {
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = false
            allowFileAccess = false
            allowContentAccess = false
            setSupportMultipleWindows(false)
        }
        view.webViewClient = PageClient(loader)
        view.webChromeClient = PageChromeClient(ASSET_HOST, dialogs, fullscreen)

        // Feature checks repeated for lint; onCreate already checked both.
        if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) {
            WebViewCompat.addWebMessageListener(view, "palaverNative", setOf(ORIGIN), bridge)
        }
        if (WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            WebViewCompat.addDocumentStartJavaScript(view, bridgeScript(), setOf(ORIGIN))
        }
        view.loadUrl("$ORIGIN/index.html")
        webView = view
        return view
    }

    /** Serves the app from its assets; other links open outside the app. */
    private inner class PageClient(private val loader: WebViewAssetLoader) : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
            loader.shouldInterceptRequest(request.url)

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val url = request.url
            if (url.scheme == "https" && url.host == ASSET_HOST) return false
            openExternal(url.toString())
            return true
        }

        /** Navigations shouldOverrideUrlLoading never sees (a form's POST): only the app may load. */
        override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
            val uri = url.toUri()
            if (uri.scheme == "https" && uri.host == ASSET_HOST) return
            view.stopLoading()
            if (view.canGoBack()) view.goBack() else view.loadUrl("$ORIGIN/index.html")
        }

        /** Renderer crashed or killed: recreates the activity. */
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            root.removeView(view)
            view.destroy()
            webView = null
            recreate()
            return true
        }
    }

    /** The bridge bundle plus the page's synchronous start config. */
    private fun bridgeScript(): String {
        val bundle = assets.open("bridge.js").bufferedReader().use { it.readText() }
        val config = JSONObject()
            .put("version", BuildConfig.VERSION_NAME)
            .put("webview", WebViewCompat.getCurrentWebViewPackage(this)?.versionName ?: "")
            .put("osVersion", Build.VERSION.RELEASE)
            .put("arch", Build.SUPPORTED_ABIS.firstOrNull() ?: "")
            .put("languages", JSONArray(LocaleList.getDefault().toLanguageTags().split(",").filter { it.isNotEmpty() }))
            .put("screenCapture", WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_ARRAY_BUFFER))
        return "$bundle\npalaverAndroid.install($config);"
    }

    /** Page text zoom: Android's font scale (#55) or 100 %. */
    fun applyFontScale(follow: Boolean) {
        webView?.settings?.textZoom = if (follow) (resources.configuration.fontScale * 100).roundToInt() else 100
    }

    /** A tapped message notification names the channel to open; a palaver-join: link a sign-in code. */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        openChannelOf(intent)
        joinLinkOf(intent)
    }

    /** Any app can send it: the page asks before it signs in (JoinLinkConfirm). */
    private fun joinLinkOf(intent: Intent?) {
        val uri = intent?.takeIf { it.action == Intent.ACTION_VIEW }?.data ?: return
        if (uri.scheme == JOIN_SCHEME) bridge.joinLink(uri.toString())
    }

    private fun openChannelOf(intent: Intent?) {
        // 0: the queue of waiting accounts (pendingTarget in shared/bridge.ts).
        val id = intent?.getLongExtra(Notifications.EXTRA_CHANNEL, -1L) ?: -1L
        val server = intent?.getStringExtra(Notifications.EXTRA_SERVER) ?: return
        // Exported activity: only the signature of our own notification intents counts.
        val signature = intent.getStringExtra(Notifications.EXTRA_SIGNATURE)
        if (id >= 0 && Notifications.verified(this, server, id, signature)) bridge.openChannel(server, id)
    }

    /** Keeps the page running off screen during a call (#16, [CallWebView]). */
    fun keepPageRunning(on: Boolean) {
        webView?.keepRunning = on
    }

    override fun onUserInteraction() {
        super.onUserInteraction()
        lastInteraction = SystemClock.elapsedRealtime()
    }

    /** Seconds since the last touch or key in the app. */
    fun idleSeconds(): Long = (SystemClock.elapsedRealtime() - lastInteraction) / 1000

    /** Window background and system bar icon colours for the page's theme setting. */
    fun applyTheme(setting: String) {
        themeSetting = setting
        val systemDark =
            resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
        val dark = setting == "dark" || setting == "neon" || (setting == "system" && systemDark)
        root.setBackgroundColor(
            when {
                setting == "neon" -> NEON_BACKGROUND
                setting == "office" -> OFFICE_BACKGROUND
                dark -> DARK_BACKGROUND
                else -> LIGHT_BACKGROUND
            },
        )
        val style =
            if (dark) {
                SystemBarStyle.dark(Color.TRANSPARENT)
            } else {
                SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
            }
        enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style)
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        applyTheme(themeSetting)
    }

    /** Copies text to the clipboard, marked sensitive (Android 13+). */
    fun copyText(text: String) {
        val clip = ClipData.newPlainText("Palaver", text)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            clip.description.extras = PersistableBundle().apply {
                putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
            }
        }
        getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
    }

    /** Opens http(s) and mailto links in another app. */
    fun openExternal(url: String) {
        val uri = url.toUri()
        if (uri.scheme !in setOf("https", "http", "mailto")) return
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri))
        } catch (_: ActivityNotFoundException) {
            Toast.makeText(this, R.string.no_app_for_link, Toast.LENGTH_SHORT).show()
        }
    }

    override fun onStart() {
        super.onStart()
        bridge.background(false)
    }

    override fun onStop() {
        bridge.background(true)
        super.onStop()
    }

    override fun onDestroy() {
        bridge.close()
        // Finishing ends the call and screen sharing.
        if (isFinishing) {
            screenCapture.stop(notify = false)
            CallService.hide(this)
        }
        webView?.destroy()
        webView = null
        super.onDestroy()
    }

    companion object {
        private const val ASSET_HOST = WebViewAssetLoader.DEFAULT_DOMAIN
        const val ORIGIN = "https://$ASSET_HOST"
        private const val JOIN_SCHEME = "palaver-join"

        // bg-0 of the design tokens per theme.
        private const val DARK_BACKGROUND = 0xFF0E1013.toInt()
        private const val LIGHT_BACKGROUND = 0xFFE8E5DE.toInt()
        private const val NEON_BACKGROUND = 0xFF0A0514.toInt()
        private const val OFFICE_BACKGROUND = 0xFFE6EAF0.toInt()
    }
}
