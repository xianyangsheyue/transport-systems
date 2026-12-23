package db

import (
	"context"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New 创建主业务连接池并确认数据库可用。
// 连接串优先读环境变量 DATABASE_URL。
func New(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres@localhost:5432/traffic?sslmode=disable"
	}
	return NewWithDSN(ctx, dsn, 8)
}

// NewNL2SQL 创建 NL2SQL 专用的最小权限只读连接池。
// 未配置 NL2SQL_DATABASE_URL 时返回 (nil, nil)，由调用方决定回退与告警策略。
func NewNL2SQL(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("NL2SQL_DATABASE_URL")
	if dsn == "" {
		return nil, nil
	}
	return NewWithDSN(ctx, dsn, 4)
}

// NewWithDSN 按指定连接串与最大连接数初始化连接池。
func NewWithDSN(ctx context.Context, dsn string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
