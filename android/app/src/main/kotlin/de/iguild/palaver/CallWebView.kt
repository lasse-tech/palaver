// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.content.Context
import android.util.AttributeSet
import android.view.View
import android.webkit.WebView

/**
 * WebView that keeps its page running during a call (#16): while
 * [keepRunning] is set it reports its window as visible and keeps the
 * renderer priority important.
 */
class CallWebView @JvmOverloads constructor(context: Context, attrs: AttributeSet? = null) :
    WebView(context, attrs) {
    /** Real window visibility, as last reported. */
    private var windowVisibility = View.VISIBLE

    var keepRunning = false
        set(value) {
            if (field == value) return
            field = value
            setRendererPriorityPolicy(RENDERER_PRIORITY_IMPORTANT, !value)
            super.onWindowVisibilityChanged(if (value) View.VISIBLE else windowVisibility)
        }

    override fun onWindowVisibilityChanged(visibility: Int) {
        windowVisibility = visibility
        super.onWindowVisibilityChanged(if (keepRunning) View.VISIBLE else visibility)
    }
}
