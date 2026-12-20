// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// NewToken returns a random 256-bit token (URL-safe, unpadded) and its SHA-256 hash.
func NewToken() (token string, hash []byte) {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf) // never fails (crypto/rand)
	token = base64.RawURLEncoding.EncodeToString(buf)
	return token, HashToken(token)
}

// HashToken returns the stored SHA-256 hash of a token.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
