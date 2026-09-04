package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	passwordHashPrefix = "sha256"
	passwordSaltSize   = 16
)

func hashPassword(password string) ([]byte, error) {
	salt := make([]byte, passwordSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate password salt: %w", err)
	}

	sum := passwordDigest(salt, password)
	encoded := fmt.Sprintf("%s$%s$%s", passwordHashPrefix, hex.EncodeToString(salt), hex.EncodeToString(sum[:]))
	return []byte(encoded), nil
}

func verifyPassword(encoded []byte, password string) bool {
	parts := strings.Split(string(encoded), "$")
	if len(parts) != 3 || parts[0] != passwordHashPrefix {
		return false
	}

	salt, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}

	got := passwordDigest(salt, password)
	return subtle.ConstantTimeCompare(got[:], want) == 1
}

func passwordDigest(salt []byte, password string) [sha256.Size]byte {
	data := make([]byte, 0, len(salt)+len(password))
	data = append(data, salt...)
	data = append(data, password...)
	return sha256.Sum256(data)
}
