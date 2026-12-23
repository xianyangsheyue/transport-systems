package auth

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// HashPassword 使用 bcrypt 生成密码哈希。
func HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerifyPassword 校验明文密码与存储哈希。
// 优先按 bcrypt 校验；若历史库仍存有 32 位旧 MD5 哈希，也兼容校验并提示调用方自动升级为 bcrypt。
func VerifyPassword(storedHash, plain string) (ok bool, needsUpgrade bool) {
	if storedHash == "" || plain == "" {
		return false, false
	}
	if strings.HasPrefix(storedHash, "$2a$") ||
		strings.HasPrefix(storedHash, "$2b$") ||
		strings.HasPrefix(storedHash, "$2y$") {
		return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(plain)) == nil, false
	}

	// 兼容旧版未迁移的 MD5 哈希（仅 32 位十六进制），登录成功后自动升级为 bcrypt。
	if len(storedHash) == 32 {
		sum := md5.Sum([]byte(plain))
		computed := hex.EncodeToString(sum[:])
		if subtle.ConstantTimeCompare([]byte(strings.ToLower(storedHash)), []byte(computed)) == 1 {
			return true, true
		}
	}
	return false, false
}
