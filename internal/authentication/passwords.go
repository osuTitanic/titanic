package authentication

import (
	"crypto/md5"
	"encoding/hex"
	"maps"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// TODO: Make password cache bounded

var (
	passwordCache   = map[string]bool{}
	passwordCacheMu sync.RWMutex
)

func PasswordMd5(password string) string {
	sum := md5.Sum([]byte(password))
	return hex.EncodeToString(sum[:])
}

func CreatePasswordHash(password string) (string, error) {
	return CreatePasswordHashFromMd5(PasswordMd5(password))
}

func VerifyPasswordHash(password string, hash string) bool {
	return VerifyPasswordHashFromMd5(PasswordMd5(password), hash)
}

func CreatePasswordHashFromMd5(md5 string) (string, error) {
	hashedBytes, err := bcrypt.GenerateFromPassword(
		[]byte(md5),
		bcrypt.DefaultCost,
	)
	return string(hashedBytes), err
}

func GetPasswordCache() map[string]bool {
	passwordCacheMu.RLock()
	defer passwordCacheMu.RUnlock()

	return maps.Clone(passwordCache)
}

func ClearPasswordCache() {
	passwordCacheMu.Lock()
	passwordCache = map[string]bool{}
	passwordCacheMu.Unlock()
}

func VerifyPasswordHashFromMd5(md5Hex string, hash string) bool {
	cacheKey := md5Hex + ":" + hash

	passwordCacheMu.RLock()
	cached, exists := passwordCache[cacheKey]
	passwordCacheMu.RUnlock()
	if exists {
		return cached
	}

	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(md5Hex))
	ok := err == nil

	if !ok {
		// don't store in cache if password is wrong
		return false
	}

	passwordCacheMu.Lock()
	passwordCache[cacheKey] = ok
	passwordCacheMu.Unlock()
	return ok
}
