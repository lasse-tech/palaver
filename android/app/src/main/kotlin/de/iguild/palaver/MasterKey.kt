// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import org.bouncycastle.crypto.generators.SCrypt
import java.text.Normalizer

/**
 * Master key of docs/e2ee.md: scrypt (N = 2^17, r = 8, p = 1, 32 bytes) over
 * the NFKC-normalized UTF-8 password; identical to Node's `crypto.scrypt` (MasterKeyTest).
 */
object MasterKey {
    private const val N = 1 shl 17
    private const val R = 8
    private const val P = 1
    private const val LENGTH = 32

    fun derive(password: String, salt: ByteArray): ByteArray {
        val normalized = Normalizer.normalize(password, Normalizer.Form.NFKC)
        return SCrypt.generate(normalized.toByteArray(Charsets.UTF_8), salt, N, R, P, LENGTH)
    }
}
