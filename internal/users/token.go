package users

import (
	"crypto/sha256"
	"encoding/base64"
)

const tokenSize = 32

// newToken returns a random token that is safe in URLs, and the hash to store.
func newToken() (token string, hash []byte) {
	token = base64.RawURLEncoding.EncodeToString(randomBytes(tokenSize))
	return token, hashToken(token)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
