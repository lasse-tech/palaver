// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import org.junit.Assert.assertEquals
import org.junit.Test
import java.net.InetAddress

/** Link previews must never reach private or reserved addresses. */
class LinkFetcherTest {
    @Test
    fun publicAddresses() {
        val cases = mapOf(
            "93.184.215.14" to true,
            "2606:2800:21f:cb07:6820:80da:af6b:8b2c" to true,
            "10.1.2.3" to false,
            "172.20.0.1" to false,
            "192.168.0.39" to false,
            "127.0.0.1" to false,
            "169.254.1.1" to false,
            "100.64.0.1" to false,
            "0.0.0.0" to false,
            "240.0.0.1" to false,
            "::1" to false,
            "fe80::1" to false,
            "fd00::1" to false,
        )
        for ((ip, public) in cases) {
            assertEquals(ip, public, LinkFetcher.isPublic(InetAddress.getByName(ip)))
        }
    }
}
