// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.Manifest
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.webkit.PermissionRequest
import android.webkit.ValueCallback
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.FileProvider
import java.io.File

/** System dialogs the page waits on: permissions, screen capture consent, file pickers. */
class SystemDialogs(private val activity: ComponentActivity) {
    private var pendingAsk: ((Boolean) -> Unit)? = null
    private var pendingMedia: PermissionRequest? = null
    private var pendingCapture: ((Int, Intent?) -> Unit)? = null
    private var pendingFiles: ValueCallback<Array<Uri>>? = null
    private var pendingPhoto: Pair<File, ValueCallback<Array<Uri>>>? = null
    private var pendingSave: Pair<ByteArray, (Boolean) -> Unit>? = null

    private val permission =
        activity.registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
            val done = pendingAsk ?: return@registerForActivityResult
            pendingAsk = null
            done(granted)
        }

    private val mediaPermissions =
        activity.registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { _ ->
            val request = pendingMedia ?: return@registerForActivityResult
            pendingMedia = null
            val granted = request.resources.filter { r -> mediaPermission[r]?.let(::has) == true }
            if (granted.isEmpty()) request.deny() else request.grant(granted.toTypedArray())
        }

    private val captureConsent =
        activity.registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val done = pendingCapture ?: return@registerForActivityResult
            pendingCapture = null
            done(result.resultCode, if (result.resultCode == Activity.RESULT_OK) result.data else null)
        }

    private val fileChooser =
        activity.registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val done = pendingFiles ?: return@registerForActivityResult
            pendingFiles = null
            done.onReceiveValue(if (result.resultCode == Activity.RESULT_OK) chosenFiles(result.data) else null)
        }

    private val takePicture =
        activity.registerForActivityResult(ActivityResultContracts.TakePicture()) { taken ->
            val (photo, done) = pendingPhoto ?: return@registerForActivityResult
            pendingPhoto = null
            if (!taken) {
                done.onReceiveValue(null)
                return@registerForActivityResult
            }
            // Decoding a camera photo takes a moment: off the main thread.
            Thread {
                val shrunk = Photos.shrink(photo)
                activity.runOnUiThread { done.onReceiveValue(shrunk?.let { arrayOf(fileUri(it)) }) }
            }.start()
        }

    private val createDocument =
        activity.registerForActivityResult(ActivityResultContracts.CreateDocument("text/plain")) { writeSave(it) }

    private val createFile =
        activity.registerForActivityResult(ActivityResultContracts.CreateDocument("application/octet-stream")) {
            writeSave(it)
        }

    /** A runtime permission: at once if granted, else after the system dialog. */
    fun ask(name: String, done: (Boolean) -> Unit) {
        if (has(name)) {
            done(true)
            return
        }
        pendingAsk?.invoke(false)
        pendingAsk = done
        permission.launch(name)
    }

    /** The page's microphone or camera request: granted at once or after the system dialog; false if it is neither. */
    fun askCapture(request: PermissionRequest): Boolean {
        val wanted = request.resources.filter { it in mediaPermission }
        if (wanted.isEmpty()) return false
        val missing = wanted.mapNotNull { mediaPermission[it] }.filterNot(::has)
        if (missing.isEmpty()) {
            request.grant(wanted.toTypedArray())
            return true
        }
        pendingMedia?.deny()
        pendingMedia = request
        mediaPermissions.launch(missing.toTypedArray())
        return true
    }

    fun cancelCapture(request: PermissionRequest) {
        if (pendingMedia == request) pendingMedia = null
    }

    private fun has(name: String): Boolean = activity.checkSelfPermission(name) == PackageManager.PERMISSION_GRANTED

    /** The screen capture consent dialog; data null if declined. */
    fun askScreenCapture(consent: Intent, done: (Int, Intent?) -> Unit) {
        pendingCapture?.invoke(Activity.RESULT_CANCELED, null)
        pendingCapture = done
        captureConsent.launch(consent)
    }

    /** Opens the file picker for the page's file input; false if none exists. */
    fun chooseFiles(intent: Intent, callback: ValueCallback<Array<Uri>>): Boolean {
        pendingFiles?.onReceiveValue(null)
        pendingFiles = callback
        try {
            fileChooser.launch(intent)
        } catch (_: ActivityNotFoundException) {
            pendingFiles = null
            return false
        }
        return true
    }

    /**
     * A capture input (`capture` on an image input): the camera app takes a photo; false if there is none.
     * An app that declares CAMERA must hold it for the camera app's intent too.
     */
    fun takePhoto(callback: ValueCallback<Array<Uri>>): Boolean {
        if (has(Manifest.permission.CAMERA)) return launchCamera(callback)
        ask(Manifest.permission.CAMERA) { granted ->
            if (!granted || !launchCamera(callback)) callback.onReceiveValue(null)
        }
        return true
    }

    private fun launchCamera(callback: ValueCallback<Array<Uri>>): Boolean {
        pendingFiles?.onReceiveValue(null)
        pendingFiles = null
        pendingPhoto?.second?.onReceiveValue(null)
        val photo = File(activity.cacheDir, "photos/capture.jpg").apply { parentFile?.mkdirs() }
        pendingPhoto = photo to callback
        try {
            takePicture.launch(fileUri(photo))
        } catch (_: ActivityNotFoundException) {
            pendingPhoto = null
            return false
        }
        return true
    }

    private fun fileUri(file: File): Uri = FileProvider.getUriForFile(activity, "${activity.packageName}.files", file)

    fun saveTextFile(name: String, content: String, done: (Boolean) -> Unit) {
        pendingSave?.second?.invoke(false)
        pendingSave = content.toByteArray(Charsets.UTF_8) to done
        createDocument.launch(name)
    }

    fun saveFile(name: String, content: ByteArray, done: (Boolean) -> Unit) {
        pendingSave?.second?.invoke(false)
        pendingSave = content to done
        createFile.launch(name)
    }

    /** Several files come as clip data, one as the intent's data. */
    private fun chosenFiles(data: Intent?): Array<Uri>? {
        val clip = data?.clipData
        if (clip != null) return Array(clip.itemCount) { clip.getItemAt(it).uri }
        return data?.data?.let { arrayOf(it) }
    }

    /** Writes the pending save to the chosen file; null: cancelled. */
    private fun writeSave(uri: Uri?) {
        val (content, done) = pendingSave ?: return
        pendingSave = null
        val stream = uri?.let { activity.contentResolver.openOutputStream(it, "wt") }
        if (stream == null) {
            done(false)
            return
        }
        stream.use { it.write(content) }
        done(true)
    }

    private companion object {
        /** Android permission behind each WebView capture resource. */
        val mediaPermission = mapOf(
            PermissionRequest.RESOURCE_AUDIO_CAPTURE to Manifest.permission.RECORD_AUDIO,
            PermissionRequest.RESOURCE_VIDEO_CAPTURE to Manifest.permission.CAMERA,
        )
    }
}
