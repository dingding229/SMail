// Package factory 在应用组装时选择存储实现。
package factory

import (
	"context"
	"fmt"
	"smail/internal/store"
	"smail/internal/store/postgres"
	"smail/internal/store/sqlite"
)

func Open(ctx context.Context, driver, dsn string) (store.Repository, store.SearchIndex, error) {
	switch driver {
	case "sqlite":
		db, err := sqlite.New(ctx, dsn)
		if err != nil {
			return nil, nil, err
		}
		return db, db, nil
	case "postgres":
		return postgres.New(ctx, dsn)
	default:
		return nil, nil, fmt.Errorf("不支持的数据库驱动")
	}
}
