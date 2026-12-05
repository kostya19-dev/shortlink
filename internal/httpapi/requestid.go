package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
)

type requestIDKey struct{}

func requestID(r *http.Request) string {
	id := r.Header.Get("X-Request-ID")
	valid := id != "" && len(id) <= 128
	for _, c := range id {
		if c <= ' ' || c > '~' {
			valid = false
			break
		}
	}
	if valid {
		return id
	}
	var data [16]byte
	rand.Read(data[:])
	return hex.EncodeToString(data[:])
}
