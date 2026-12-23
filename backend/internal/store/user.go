package store

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"

	"transport-api/internal/auth"
)

type User struct {
	UserID   int    `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Authenticate 校验用户名和密码（bcrypt，并透明升级旧版 MD5 哈希）；失败返回 (nil, nil)。
func (s *Store) Authenticate(ctx context.Context, username, password string) (*User, error) {
	var (
		u            User
		passwordHash string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, username, role, password_hash
		FROM sys_user
		WHERE username = $1
		  AND status = 'active'`, username).
		Scan(&u.UserID, &u.Username, &u.Role, &passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	ok, needsUpgrade := auth.VerifyPassword(passwordHash, password)
	if !ok {
		return nil, nil
	}

	if needsUpgrade {
		if newHash, err := auth.HashPassword(password); err == nil {
			if _, err := s.pool.Exec(ctx, `
				UPDATE sys_user SET password_hash = $1 WHERE user_id = $2`,
				newHash, u.UserID); err != nil {
				log.Printf("[auth] 自动升级用户 %s 密码哈希失败: %v", u.Username, err)
			}
		}
	}

	return &u, nil
}
