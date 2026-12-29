package domain

import (
	"crypto/sha256"
	"encoding/hex"
)

// DocumentIDFor identifies the exact serialized bytes of an immutable document.
func DocumentIDFor(document string) string {
	sum := sha256.Sum256([]byte(document))
	return hex.EncodeToString(sum[:])
}

func ValidDocumentID(id string) bool {
	if len(id) != sha256.Size*2 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
