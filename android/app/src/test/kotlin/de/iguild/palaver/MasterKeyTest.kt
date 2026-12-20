// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package de.iguild.palaver

import org.junit.Assert.assertEquals
import org.junit.Test

class MasterKeyTest {
    /**
     * Vector: Node 22 crypto.scryptSync("Pälaver-fi Test 🔑", salt 00…0f, 32,
     * { N: 2 ** 17, r: 8, p: 1 }); input unnormalized (decomposed "ä", "ﬁ") to cover NFKC.
     */
    @Test
    fun matchesNode() {
        val salt = ByteArray(16) { it.toByte() }
        val key = MasterKey.derive("Pälaver-ﬁ Test 🔑", salt)
        assertEquals(
            "6015d793598c3247d9687417476b15132cd5b8edbc32b768128a589dded92e08",
            key.joinToString("") { "%02x".format(it) },
        )
    }
}
