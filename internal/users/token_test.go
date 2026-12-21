package users

import (
	"bytes"
	"net/url"
	"testing"
)

func TestNewToken(t *testing.T) {
	token, hash := newToken()
	other, _ := newToken()
	if token == other {
		t.Error("two tokens are equal")
	}
	if len(token) != 43 || url.PathEscape(token) != token {
		t.Errorf("token %q is not 32 bytes that are safe in a URL", token)
	}
	if !bytes.Equal(hash, hashToken(token)) || bytes.Contains(hash, []byte(token)) {
		t.Error("hash does not match the token")
	}
}
