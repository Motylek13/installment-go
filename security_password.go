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
	argon2Prefix    = "argon2id:"
	bcryptPrefix    = "bcrypt:"
	minPasswordDev  = 6
	minPasswordProd = 10
	maxPasswordLen  = 128 // ограничение: очень длинный вход в Argon2 — вектор DoS
)

func passwordMinLength() int {
	if isProduction() {
		return minPasswordProd
	}
	return minPasswordDev
}

// commonWeakPasswords — небольшой блок-лист самых частых паролей и дефолтов.
// Сравнение по lower-case; применяется в production.
var commonWeakPasswords = map[string]struct{}{
	"password": {}, "passw0rd": {}, "password1": {}, "password123": {},
	"12345678": {}, "123456789": {}, "1234567890": {}, "11111111": {},
	"qwerty": {}, "qwertyui": {}, "qwerty123": {}, "qwerty12345": {},
	"abc12345": {}, "iloveyou": {}, "admin123": {}, "administrator": {},
	"letmein": {}, "welcome1": {}, "welcome123": {}, "changeme": {},
	"secret123": {}, "monkey123": {}, "dragon123": {}, "football1": {},
	"baseball1": {}, "superman1": {}, "trustno1": {}, "passw0rd1": {},
}

func validatePasswordPolicy(password string) error {
	n := len(password)
	if n < passwordMinLength() {
		return fmt.Errorf("пароль должен быть не короче %d символов", passwordMinLength())
	}
	if n > maxPasswordLen {
		return fmt.Errorf("пароль слишком длинный (максимум %d символов)", maxPasswordLen)
	}
	if strings.TrimSpace(password) == "" {
		return errors.New("пароль не может состоять только из пробелов")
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
	if _, bad := commonWeakPasswords[strings.ToLower(strings.TrimSpace(password))]; bad {
		return errors.New("этот пароль слишком распространён — выберите более надёжный")
	}
	if isLowEntropyPassword(password) {
		return errors.New("пароль слишком простой — избегайте повторяющихся и последовательных символов")
	}
	return nil
}

// isLowEntropyPassword отбраковывает явно слабые пароли: мало уникальных
// символов, доминирование одного символа (например "Aaaaaaaaaa1") или
// целиком монотонная последовательность ("abcdefghij").
func isLowEntropyPassword(password string) bool {
	rs := []rune(password)
	counts := map[rune]int{}
	maxCount := 0
	for _, r := range rs {
		counts[r]++
		if counts[r] > maxCount {
			maxCount = counts[r]
		}
	}
	if len(counts) < 3 {
		return true
	}
	// Один символ занимает 60%+ длины пароля.
	if maxCount*100 >= len(rs)*60 {
		return true
	}
	return isSequentialRun(password)
}

func isSequentialRun(s string) bool {
	rs := []rune(s)
	if len(rs) < 4 {
		return false
	}
	asc, desc := true, true
	for i := 1; i < len(rs); i++ {
		if rs[i]-rs[i-1] != 1 {
			asc = false
		}
		if rs[i-1]-rs[i] != 1 {
			desc = false
		}
	}
	return asc || desc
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
