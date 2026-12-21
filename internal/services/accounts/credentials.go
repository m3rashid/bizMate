// Package accounts owns credential handling shared by signup, login, password reset, email change and reauth.
package accounts

import (
	"golang.org/x/crypto/bcrypt"
)

// DummyPasswordHash equalizes timing of "no such account" and wrong-provider paths via bcrypt, preventing enumeration.
const DummyPasswordHash = "$2a$14$Ujd6QmqLoQVlkssjby1N..XWg6bMxtPXgOQjE8OI8R2ichQfYFuqy"

const bcryptCost = 14

// ExceedsBcryptLimit reports a password longer than bcrypt reads (72 bytes); the validator counts characters.
func ExceedsBcryptLimit(password string) bool {
	return len(password) > 72
}

func ComparePassword(hashedPassword string, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password)) == nil
}

func HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}
