package service

import "golang.org/x/crypto/bcrypt"

const maxPasswordBytes = 72

func hashPassword(password string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

func verifyPassword(encoded []byte, password string) bool {
	if len(password) > maxPasswordBytes {
		return false
	}
	return bcrypt.CompareHashAndPassword(encoded, []byte(password)) == nil
}
