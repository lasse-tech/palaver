// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.content.Intent
import android.net.Uri
import android.view.View
import android.webkit.PermissionRequest
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebView

/** Microphone and camera requests, file inputs and element fullscreen of the page. */
class PageChromeClient(
    private val host: String,
    private val dialogs: SystemDialogs,
    private val fullscreen: StreamFullscreen,
) : WebChromeClient() {
    /** Grants microphone and camera to the app's own origin only; denies everything else. */
    override fun onPermissionRequest(request: PermissionRequest) {
        val ours = request.origin.scheme == "https" && request.origin.host == host
        if (!ours || !dialogs.askCapture(request)) request.deny()
    }

    override fun onPermissionRequestCanceled(request: PermissionRequest) {
        dialogs.cancelCapture(request)
    }

    /** Accept list and `multiple` of the input become the picker's MIME types and extra; `capture` takes a photo. */
    override fun onShowFileChooser(
        webView: WebView,
        callback: ValueCallback<Array<Uri>>,
        params: FileChooserParams,
    ): Boolean {
        if (params.isCaptureEnabled && params.acceptTypes.any { it.startsWith("image/") }) return dialogs.takePhoto(callback)
        val intent = params.createIntent()
            .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == FileChooserParams.MODE_OPEN_MULTIPLE)
        return dialogs.chooseFiles(intent, callback)
    }

    override fun onShowCustomView(view: View, callback: CustomViewCallback) {
        fullscreen.enter(view, callback)
    }

    override fun onHideCustomView() {
        fullscreen.leave()
    }
}
