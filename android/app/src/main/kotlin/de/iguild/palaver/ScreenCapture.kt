// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.app.Activity
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.PixelFormat
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.media.ImageReader
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.Looper
import android.os.SystemClock
import androidx.core.graphics.createBitmap
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.max
import kotlin.math.roundToInt

/**
 * Screen sharing (#15): MediaProjection frames as JPEG to the page, which
 * publishes them via a canvas (bridge.ts captureScreen). Next frame only
 * after [frameDone], at most [maxFps].
 */
class ScreenCapture(
    private val activity: Activity,
    private val onFrame: (ByteArray) -> Unit,
    private val onStopped: () -> Unit,
) {
    private val manager = activity.getSystemService(MediaProjectionManager::class.java)
    private val main = Handler(Looper.getMainLooper())

    private var thread: HandlerThread? = null
    private var worker: Handler? = null
    private var projection: MediaProjection? = null
    private var display: VirtualDisplay? = null
    /** Written on the main thread, read on the worker. */
    @Volatile
    private var reader: ImageReader? = null

    /** The page has drawn the last frame and wants the next. */
    private val pageReady = AtomicBoolean(true)

    /** Long side and frame rate of the current share; read on the worker. */
    @Volatile private var maxSide = 1280

    @Volatile private var maxFps = 15
    // Worker thread only.
    private var lastFrame = 0L
    private var retryPosted = false

    private var bitmap: Bitmap? = null
    private var padded: ByteBuffer? = null
    private val jpeg = ByteArrayOutputStream()

    val active: Boolean get() = projection != null

    /** Size of the captured picture (after scaling); null while not capturing. */
    val size: Pair<Int, Int>? get() = reader?.let { it.width to it.height }

    /** The system's consent dialog (which screen or app to share). */
    fun consentIntent(): Intent = manager.createScreenCaptureIntent()

    /** Starts capturing; the service must already run in media projection type. */
    fun start(resultCode: Int, data: Intent, maxSide: Int, fps: Int) {
        stop(notify = false)
        this.maxSide = maxSide.coerceIn(MIN_SIDE, MAX_SIDE)
        this.maxFps = fps.coerceIn(1, MAX_FPS)
        val p = manager.getMediaProjection(resultCode, data) ?: run {
            onStopped()
            return
        }
        val t = HandlerThread("screen-capture").also { it.start() }
        val h = Handler(t.looper)
        thread = t
        worker = h
        projection = p
        pageReady.set(true)
        // Callback before the virtual display (Android 14+).
        p.registerCallback(
            object : MediaProjection.Callback() {
                override fun onStop() {
                    main.post { stop(notify = true) }
                }

                override fun onCapturedContentResize(width: Int, height: Int) {
                    main.post { resize(width, height) }
                }
            },
            h,
        )
        val (w, h0) = scaled(screenWidth(), screenHeight())
        val r = newReader(w, h0)
        display = p.createVirtualDisplay(
            "palaver-screen",
            w,
            h0,
            activity.resources.displayMetrics.densityDpi,
            DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,
            r.surface,
            null,
            h,
        )
    }

    /** The page drew the last frame: the newest image goes next. */
    fun frameDone() {
        pageReady.set(true)
        worker?.post { reader?.let(::encode) }
    }

    /** Ends sharing; tells the page unless it asked for it itself. */
    fun stop(notify: Boolean) {
        val p = projection ?: return
        projection = null
        display?.release()
        display = null
        p.stop()
        // Reader closed on the worker.
        val r = reader
        val t = thread
        reader = null
        thread = null
        worker?.post {
            r?.close()
            t?.quitSafely()
        }
        worker = null
        if (notify) onStopped()
    }

    /** The captured content changed size (rotation, a shared app window). */
    private fun resize(width: Int, height: Int) {
        val d = display ?: return
        if (width <= 0 || height <= 0) return
        val (w, h) = scaled(width, height)
        val old = reader
        if (old != null && old.width == w && old.height == h) return
        val r = newReader(w, h)
        d.resize(w, h, activity.resources.displayMetrics.densityDpi)
        d.surface = r.surface
        worker?.post { old?.close() }
    }

    private fun newReader(w: Int, h: Int): ImageReader {
        val r = ImageReader.newInstance(w, h, PixelFormat.RGBA_8888, 2)
        r.setOnImageAvailableListener({ encode(it) }, worker)
        reader = r
        return r
    }

    /** Worker thread: the newest image as JPEG to the page, if ready; else retried later. */
    private fun encode(r: ImageReader) {
        if (!pageReady.get() || r !== reader) return
        val wait = lastFrame + 1000 / maxFps - SystemClock.elapsedRealtime()
        if (wait > 0) {
            if (!retryPosted) {
                retryPosted = true
                worker?.postDelayed({
                    retryPosted = false
                    reader?.let(::encode)
                }, wait)
            }
            return
        }
        val image = try {
            r.acquireLatestImage()
        } catch (_: IllegalStateException) {
            null // closed by a resize or stop
        } ?: return
        image.use {
            val now = SystemClock.elapsedRealtime()
            val plane = it.planes[0]
            val w = it.width
            val h = it.height
            // Bitmap as wide as a padded row, cropped afterwards.
            val rowWidth = plane.rowStride / plane.pixelStride
            val b = bitmap?.takeIf { bm -> bm.width == rowWidth && bm.height == h }
                ?: createBitmap(rowWidth, h).also { bm -> bitmap = bm }
            // Last row unpadded: copy into a full-size buffer if short.
            val needed = plane.rowStride * h
            val source = plane.buffer
            if (source.remaining() >= needed) {
                b.copyPixelsFromBuffer(source)
            } else {
                val full = padded?.takeIf { buf -> buf.capacity() == needed }
                    ?: ByteBuffer.allocateDirect(needed).also { buf -> padded = buf }
                full.clear()
                full.put(source)
                full.rewind()
                b.copyPixelsFromBuffer(full)
            }
            val frame = if (rowWidth == w) b else Bitmap.createBitmap(b, 0, 0, w, h)
            jpeg.reset()
            frame.compress(Bitmap.CompressFormat.JPEG, JPEG_QUALITY, jpeg)
            if (frame !== b) frame.recycle()
            val bytes = jpeg.toByteArray()
            lastFrame = now
            pageReady.set(false)
            main.post { if (projection != null) onFrame(bytes) }
        }
    }

    private fun screenWidth(): Int =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            activity.windowManager.maximumWindowMetrics.bounds.width()
        } else {
            activity.resources.displayMetrics.widthPixels
        }

    private fun screenHeight(): Int =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            activity.windowManager.maximumWindowMetrics.bounds.height()
        } else {
            activity.resources.displayMetrics.heightPixels
        }

    /** Long side at most [maxSide], even sizes. */
    private fun scaled(width: Int, height: Int): Pair<Int, Int> {
        val factor = minOf(1.0, maxSide.toDouble() / max(width, height))
        fun even(v: Double) = max(2, (v / 2).roundToInt() * 2)
        return even(width * factor) to even(height * factor)
    }

    companion object {
        /** Bounds of the long side. */
        private const val MIN_SIDE = 640
        private const val MAX_SIDE = 1920
        private const val MAX_FPS = 30
        private const val JPEG_QUALITY = 70
    }
}
