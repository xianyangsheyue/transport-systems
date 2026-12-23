package store

import (
	"context"
	"database/sql/driver"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxNL2SQLRows = 100

// RunReadOnlyQuery 在只读事务中执行一条查询,限制 3 秒超时、最多返回 100 行。
// 生产环境配合独立只读账号（NL2SQL_DATABASE_URL），从数据库权限层隔离 sys_user 等敏感表。
func (s *Store) RunReadOnlyQuery(ctx context.Context, query string) ([]string, [][]any, error) {
	tx, err := s.nl2sqlDB().BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '3000'"); err != nil {
		return nil, nil, err
	}

	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	columns := make([]string, len(fields))
	for i, f := range fields {
		columns[i] = string(f.Name)
	}

	out := make([][]any, 0, 16)
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		row := make([]any, len(values))
		for i, v := range values {
			row[i] = normalizeValue(v)
		}
		out = append(out, row)
		if len(out) >= maxNL2SQLRows {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return columns, out, nil
}

var shanghaiLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

func normalizeValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		return x.In(shanghaiLoc).Format("2006-01-02 15:04:05")
	case int, int8, int16, int32, int64, float32, float64, string, bool:
		return x
	default:
		if valuer, ok := v.(driver.Valuer); ok {
			if dv, err := valuer.Value(); err == nil {
				if b, ok := dv.([]byte); ok {
					return string(b)
				}
				return dv
			}
		}
		return fmt.Sprint(x)
	}
}
