// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.graphics.Matrix
import android.os.Build
import androidx.exifinterface.media.ExifInterface
import java.io.File
import kotlin.math.max
import kotlin.math.roundToInt

/** A camera photo made fit for a profile picture: upright, at most [MAX_SIDE] px, JPEG. */
object Photos {
    /** Well inside the profile picture's limits (client/src/renderer/lib/avatar.svelte.ts: 4096 px, 5 MB). */
    private const val MAX_SIDE = 2048
    private const val QUALITY = 90

    /** Writes the shrunk photo next to [photo] and returns it; null if it cannot be read. */
    fun shrink(photo: File): File? {
        val bitmap = decode(photo) ?: return null
        val out = File(photo.parentFile, "profile.jpg")
        out.outputStream().use { bitmap.compress(Bitmap.CompressFormat.JPEG, QUALITY, it) }
        bitmap.recycle()
        photo.delete()
        return out
    }

    private fun decode(photo: File): Bitmap? =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            // Applies the EXIF orientation itself.
            ImageDecoder.decodeBitmap(ImageDecoder.createSource(photo)) { decoder, info, _ ->
                val scale = scale(info.size.width, info.size.height)
                decoder.setTargetSize((info.size.width * scale).roundToInt(), (info.size.height * scale).roundToInt())
            }
        } else {
            decodeLegacy(photo)
        }

    /** Android 8: decodes subsampled, then scales and turns by the EXIF orientation. */
    private fun decodeLegacy(photo: File): Bitmap? {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(photo.path, bounds)
        if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null
        var sample = 1
        while (max(bounds.outWidth, bounds.outHeight) / (sample * 2) >= MAX_SIDE) sample *= 2
        val raw = BitmapFactory.decodeFile(photo.path, BitmapFactory.Options().apply { inSampleSize = sample }) ?: return null
        val matrix = Matrix()
        val scale = scale(raw.width, raw.height)
        matrix.postScale(scale, scale)
        when (ExifInterface(photo.path).getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)) {
            ExifInterface.ORIENTATION_ROTATE_90 -> matrix.postRotate(90f)
            ExifInterface.ORIENTATION_ROTATE_180 -> matrix.postRotate(180f)
            ExifInterface.ORIENTATION_ROTATE_270 -> matrix.postRotate(270f)
        }
        val turned = Bitmap.createBitmap(raw, 0, 0, raw.width, raw.height, matrix, true)
        if (turned !== raw) raw.recycle()
        return turned
    }

    private fun scale(width: Int, height: Int): Float = minOf(1f, MAX_SIDE.toFloat() / max(width, height))
}
