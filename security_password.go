package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const (
	argon2Prefix  = "argon2id:"
	bcryptPrefix  = "bcrypt:"
	minPasswordDev = 6
	minPasswordProd = 10
)

func passwordMinLength() int {
	if isProduction() {
		return minPasswordProd
	}
	return minPasswordDev
}

func validatePasswordPolicy(password string) error {
	if len(password) < passwordMinLength() {
		return fmt.Errorf("пароль должен быть не короче %d символов", passwordMinLength())
	}
	if !isProduction() {
		return nil
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return errors.New("в production пароль должен содержать заглавные, строчные буквы и цифру")
	}
	return nil
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, 32)
	return argon2Prefix + base64.RawStdEncoding.EncodeToString(salt) + ":" + base64.RawStdEncoding.EncodeToString(hash)
}

func checkPassword(encoded, password string) bool {
	switch {
	case strings.HasPrefix(encoded, argon2Prefix):
		return checkArgon2Password(strings.TrimPrefix(encoded, argon2Prefix), password)
	case strings.HasPrefix(encoded, bcryptPrefix):
		return bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(encoded, bcryptPrefix)), []byte(password)) == nil
	default:
		return checkLegacySHA256Password(encoded, password)
	}
}

func checkArgon2Password(payload, password string) bool {
	parts := strings.SplitN(payload, ":", 2)
	if len(parts) != 2 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, 3, 64*1024, 4, 32)
	return subtle.ConstantTimeCompare(expected, actual) == 1
}

func checkLegacySHA256Password(encoded, password string) bool {
	parts := strings.Split(encoded, ":")
	if len(parts) != 2 {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + ":" + password))
	expected := []byte(parts[1])
	actual := []byte(hex.EncodeToString(sum[:]))
	return subtle.ConstantTimeCompare(expected, actual) == 1
}

func upgradePasswordHashIfLegacy(encoded, password string) string {
	if strings.HasPrefix(encoded, argon2Prefix) {
		return encoded
	}
	if !checkPassword(encoded, password) {
		return encoded
	}
	return hashPassword(password)
}

func hashPasswordBcryptFallback(password string) string {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return bcryptPrefix + string(hash)
}
