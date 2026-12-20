// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import org.json.JSONObject
import java.io.IOException
import java.io.InputStream
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.net.URISyntaxException
import java.nio.charset.Charset
import java.nio.charset.StandardCharsets
import java.util.Base64
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLPeerUnverifiedException
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory

/**
 * Link preview fetches: HTTPS only, public addresses only, every redirect
 * checked, size and time capped (TOTAL_MS for the whole fetch), no cookies. The desktop client
 * (client/src/main/preview.ts) follows the same rules but is a separate
 * implementation.
 *
 * The name is resolved once. The address that passed the public check is the
 * one the socket connects to (so a name that answers differently a second time
 * cannot redirect the request, DNS rebinding); TLS runs over that socket with
 * the hostname for SNI and certificate verification. This is why the request
 * is written by hand (HTTP/1.0, no keep-alive, no compression) instead of
 * going through HttpURLConnection, which would resolve the name again.
 */
object LinkFetcher {
    private const val TIMEOUT_MS = 8000

    /** All hops, header and body of one fetch together (like the desktop's AbortSignal.timeout). */
    private const val TOTAL_MS = 8000L

    /** Closes a fetch's socket at its deadline, so a trickling server cannot hold the previews thread. */
    private val deadlines = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "link-preview-deadline").apply { isDaemon = true }
    }
    private const val MAX_REDIRECTS = 5
    private const val MAX_HEADER_BYTES = 64 * 1024
    private const val MAX_PAGE_BYTES = 512 * 1024
    private const val MAX_IMAGE_BYTES = 5 * 1024 * 1024
    private const val USER_AGENT = "Mozilla/5.0 (compatible; Palaver link preview)"
    private val IMAGE_TYPES = setOf("image/jpeg", "image/png", "image/webp", "image/gif", "image/avif")
    private val HEAD_END = Regex("</head\\s*>", RegexOption.IGNORE_CASE)

    private class Fetched(val url: String, val type: String, val bytes: ByteArray)

    /** {"url", "html"} of an HTML page (its head), or null. */
    fun page(url: String): JSONObject? {
        val f = get(url, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1", MAX_PAGE_BYTES, stopAtHeadEnd = true)
            ?: return null
        if (!f.type.startsWith("text/html") && !f.type.startsWith("application/xhtml+xml")) return null
        return JSONObject().put("url", f.url).put("html", decode(f.bytes, f.type))
    }

    /** {"type", "data" (base64)} of an image, or null. */
    fun image(url: String): JSONObject? {
        val f = get(url, "image/webp,image/avif,image/jpeg,image/png,image/gif;q=0.8", MAX_IMAGE_BYTES, false)
            ?: return null
        val type = f.type.substringBefore(';').trim()
        if (type !in IMAGE_TYPES) return null
        return JSONObject().put("type", type).put("data", Base64.getEncoder().encodeToString(f.bytes))
    }

    /** Whether an address may be contacted: not private, loopback, link-local, multicast or reserved. */
    fun isPublic(a: InetAddress): Boolean {
        if (a.isAnyLocalAddress || a.isLoopbackAddress || a.isLinkLocalAddress || a.isSiteLocalAddress ||
            a.isMulticastAddress
        ) {
            return false
        }
        val b = a.address.map { it.toInt() and 0xFF }
        return when (a) {
            is Inet4Address -> !(
                b[0] == 0 ||
                    (b[0] == 100 && b[1] in 64..127) ||
                    (b[0] == 192 && b[1] == 0 && b[2] == 0) ||
                    (b[0] == 198 && b[1] in 18..19) ||
                    b[0] >= 240
                )
            is Inet6Address -> !(
                (b[0] and 0xFE) == 0xFC ||
                    a.isIPv4CompatibleAddress ||
                    // NAT64 (64:ff9b::/32) and 6to4 (2002::/16) lead to IPv4, Teredo (2001::/32) through a relay.
                    (b[0] == 0x00 && b[1] == 0x64 && b[2] == 0xFF && b[3] == 0x9B) ||
                    (b[0] == 0x20 && b[1] == 0x02) ||
                    (b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x00 && b[3] == 0x00)
                )
            else -> false
        }
    }

    /** The URI if it is an https URL without credentials; the host is resolved by [connect]. */
    private fun httpsUri(raw: String): URI? {
        val uri = try {
            URI(raw)
        } catch (_: URISyntaxException) {
            return null
        }
        if (uri.host == null || uri.scheme != "https" || uri.userInfo != null) return null
        return uri
    }

    /**
     * A TLS socket to the host, connected to an address that was checked here:
     * all addresses of the name must be public, the first that connects is used.
     */
    private fun connect(uri: URI, track: (Socket) -> Unit): SSLSocket? {
        val host = uri.host
        val port = if (uri.port > 0) uri.port else 443
        val addresses = try {
            InetAddress.getAllByName(host)
        } catch (_: IOException) {
            return null
        }
        if (addresses.isEmpty() || !addresses.all(::isPublic)) return null
        for (address in addresses) {
            val raw = Socket()
            track(raw)
            try {
                raw.soTimeout = TIMEOUT_MS
                raw.connect(InetSocketAddress(address, port), TIMEOUT_MS)
                val tls = (SSLSocketFactory.getDefault() as SSLSocketFactory)
                    .createSocket(raw, host, port, true) as SSLSocket
                tls.soTimeout = TIMEOUT_MS
                tls.startHandshake()
                if (!HttpsURLConnection.getDefaultHostnameVerifier().verify(host, tls.session)) {
                    tls.close()
                    return null
                }
                return tls
            } catch (_: SSLPeerUnverifiedException) {
                raw.close()
                return null
            } catch (_: IOException) {
                raw.close()
            }
        }
        return null
    }

    /** Status line and headers (names lower-cased), read byte by byte so the body stays in the stream. */
    private fun readHead(input: InputStream): Pair<Int, Map<String, String>>? {
        val head = java.io.ByteArrayOutputStream()
        var last4 = 0
        while (head.size() < MAX_HEADER_BYTES) {
            val b = input.read()
            if (b < 0) return null
            head.write(b)
            last4 = (last4 shl 8) or b
            if (last4 == 0x0D0A0D0A) break
        }
        if (last4 != 0x0D0A0D0A) return null
        val lines = String(head.toByteArray(), StandardCharsets.ISO_8859_1).split("\r\n")
        val status = lines.firstOrNull()?.split(' ')?.getOrNull(1)?.toIntOrNull() ?: return null
        val headers = HashMap<String, String>()
        for (line in lines.drop(1)) {
            val i = line.indexOf(':')
            if (i > 0) headers.putIfAbsent(line.substring(0, i).trim().lowercase(), line.substring(i + 1).trim())
        }
        return status to headers
    }

    private fun get(raw: String, accept: String, limit: Int, stopAtHeadEnd: Boolean): Fetched? {
        val open = AtomicReference<Socket?>(null)
        val expired = AtomicBoolean(false)
        val deadline = deadlines.schedule({
            expired.set(true)
            open.get()?.close()
        }, TOTAL_MS, TimeUnit.MILLISECONDS)
        try {
            return fetch(raw, accept, limit, stopAtHeadEnd) { socket ->
                open.set(socket)
                if (expired.get()) socket.close()
            }
        } finally {
            deadline.cancel(false)
        }
    }

    private fun fetch(raw: String, accept: String, limit: Int, stopAtHeadEnd: Boolean, track: (Socket) -> Unit): Fetched? {
        var target = raw
        repeat(MAX_REDIRECTS + 1) {
            val uri = httpsUri(target) ?: return null
            val socket = connect(uri, track) ?: return null
            try {
                val path = (uri.rawPath?.ifEmpty { null } ?: "/") + (uri.rawQuery?.let { "?$it" } ?: "")
                val authority = if (uri.port > 0) "${uri.host}:${uri.port}" else uri.host
                val request = "GET $path HTTP/1.0\r\nHost: $authority\r\nUser-Agent: $USER_AGENT\r\n" +
                    "Accept: $accept\r\nAccept-Language: de, en;q=0.8\r\nConnection: close\r\n\r\n"
                socket.outputStream.write(request.toByteArray(StandardCharsets.ISO_8859_1))
                socket.outputStream.flush()
                val input = socket.inputStream
                val (status, headers) = readHead(input) ?: return null
                val location = headers["location"]
                if (status in 300..399 && location != null) {
                    target = try {
                        uri.resolve(location).toString()
                    } catch (_: IllegalArgumentException) {
                        return null
                    }
                    return@repeat
                }
                if (status !in 200..299) return null
                val bytes = read(input, limit, stopAtHeadEnd) ?: return null
                return Fetched(uri.toString(), headers["content-type"]?.lowercase() ?: "", bytes)
            } catch (_: IOException) {
                return null
            } finally {
                socket.close()
            }
        }
        return null
    }

    /** Up to limit bytes; a page stops after its head, an image larger than limit gives null. */
    private fun read(source: InputStream, limit: Int, stopAtHeadEnd: Boolean): ByteArray? {
        val out = java.io.ByteArrayOutputStream()
        val buf = ByteArray(16 * 1024)
        source.use { input ->
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                out.write(buf, 0, n)
                if (stopAtHeadEnd && HEAD_END.containsMatchIn(String(buf, 0, n, StandardCharsets.ISO_8859_1))) break
                if (out.size() > limit) {
                    if (!stopAtHeadEnd) return null
                    break
                }
            }
        }
        return out.toByteArray().let { if (it.size > limit) it.copyOf(limit) else it }
    }

    /** The charset from the Content-Type header, else from a meta tag near the start, else UTF-8. */
    private fun decode(bytes: ByteArray, contentType: String): String {
        val fromHeader = Regex("charset=[\"']?([\\w-]+)").find(contentType)?.groupValues?.get(1)
        val head = String(bytes, 0, minOf(bytes.size, 2048), StandardCharsets.ISO_8859_1)
        val fromMeta = Regex("<meta[^>]+charset=[\"']?([\\w-]+)", RegexOption.IGNORE_CASE).find(head)
            ?.groupValues?.get(1)
        val charset = try {
            Charset.forName(fromHeader ?: fromMeta ?: "UTF-8")
        } catch (_: IllegalArgumentException) {
            StandardCharsets.UTF_8
        }
        return String(bytes, charset)
    }
}
