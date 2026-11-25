// Package postgres 是 PostgreSQL 存储的预留入口。
package postgres

import (
	"context"
	"errors"
	"smail/internal/store"
)

func New(_ context.Context, _ string) (store.Repository, store.SearchIndex, error) {
	return nil, nil, errors.New("PostgreSQL 存储暂未实现，请使用 SQLite")
}
