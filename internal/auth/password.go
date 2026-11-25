package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	passwordMemory = 64 * 1024
	passwordTime   = 3
	passwordLanes  = 1
	maxPassword    = 1024
)

const passwordPrefix = "$argon2id$v=19$m=65536,t=3,p=1$"

func validNewPassword(password string) bool {
	return len(password) <= maxPassword && utf8.RuneCountInString(password) >= 8
}

func hashPassword(password string) (string, error) {
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	key := derivePassword(password, salt[:])
	enc := base64.RawStdEncoding
	return passwordPrefix + enc.EncodeToString(salt[:]) + "$" + enc.EncodeToString(key), nil
}

func derivePassword(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, passwordTime, passwordMemory, passwordLanes, 32)
}

func verifyPassword(encoded, password string) (bool, error) {
	data, ok := strings.CutPrefix(encoded, passwordPrefix)
	saltText, keyText, separated := strings.Cut(data, "$")
	if !ok || !separated || len(saltText) != 22 || len(keyText) != 43 {
		return false, fmt.Errorf("管理员密码散列格式不受支持")
	}
	enc := base64.RawStdEncoding.Strict()
	salt, saltErr := enc.DecodeString(saltText)
	key, keyErr := enc.DecodeString(keyText)
	if saltErr != nil || keyErr != nil || len(salt) != 16 || len(key) != 32 {
		return false, fmt.Errorf("管理员密码散列无效")
	}
	return subtle.ConstantTimeCompare(derivePassword(password, salt), key) == 1, nil
}
