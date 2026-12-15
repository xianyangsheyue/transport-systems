package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type User struct {
	UserID   int    `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Authenticate 校验用户名和密码(md5,与 04_seed 一致);失败返回 (nil, nil)。
func (s *Store) Authenticate(ctx context.Context, username, password string) (*User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, username, role
		FROM sys_user
		WHERE username = $1
		  AND password_hash = md5($2)
		  AND status = 'active'`, username, password).
		Scan(&u.UserID, &u.Username, &u.Role)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}
