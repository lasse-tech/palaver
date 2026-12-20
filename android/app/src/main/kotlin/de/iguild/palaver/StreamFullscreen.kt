// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.app.Activity
import android.content.pm.ActivityInfo
import android.graphics.Color
import android.view.View
import android.webkit.WebChromeClient
import android.widget.FrameLayout
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat

/** Element fullscreen of the page over the whole window, system bars hidden. */
class StreamFullscreen(private val activity: Activity) {
    /** Next fullscreen turns to landscape (stream) or follows rotation (picture); reset after each. */
    var landscape = true

    private var current: Pair<View, WebChromeClient.CustomViewCallback>? = null

    fun enter(view: View, callback: WebChromeClient.CustomViewCallback) {
        if (current != null) {
            callback.onCustomViewHidden()
            return
        }
        current = view to callback
        view.setBackgroundColor(Color.BLACK)
        (activity.window.decorView as FrameLayout).addView(
            view,
            FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT),
        )
        WindowCompat.getInsetsController(activity.window, activity.window.decorView).apply {
            systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            hide(WindowInsetsCompat.Type.systemBars())
        }
        if (landscape) activity.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        landscape = true
    }

    fun leave() {
        val (view, _) = current ?: return
        current = null
        (activity.window.decorView as FrameLayout).removeView(view)
        WindowCompat.getInsetsController(activity.window, activity.window.decorView)
            .show(WindowInsetsCompat.Type.systemBars())
        activity.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
    }

    /** Ends fullscreen from the native side (back gesture); false if not in fullscreen. */
    fun exit(): Boolean {
        val (_, callback) = current ?: return false
        callback.onCustomViewHidden()
        leave()
        return true
    }
}
