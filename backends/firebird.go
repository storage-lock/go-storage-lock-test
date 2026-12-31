//go:build storage_lock_firebird

package backends

import (
	"context"

	_ "github.com/nakagami/firebirdsql"
	firebird_storage "github.com/storage-lock/go-firebird-storage"
	sql_based_storage "github.com/storage-lock/go-sql-based-storage"
	"github.com/storage-lock/go-storage"
	framework "github.com/storage-lock/go-storage-lock-test"
)

// firebird 的 database/sql 驱动名是 "firebirdsql"（nakagami/firebirdsql），
// 不是存储包的目录名。这里必须和驱动注册名对齐，否则连接阶段直接报
// `sql: unknown driver "firebird"`——那是驱动名写错，不是 Firebird 语义问题。
const firebirdDriverName = "firebirdsql"

func init() {
	framework.RegisterBackend("firebird", func(ctx context.Context) (storage.Storage, error) {
		dsn, err := framework.BackendFromEnv("STORAGE_LOCK_FIREBIRD_DSN")
		if err != nil {
			return nil, err
		}
		options := sql_based_storage.NewSqlBasedStorageOptions().
			SetConnectionManager(storage.NewDsnConnectionManager(firebirdDriverName, dsn))
		return firebird_storage.NewFirebirdStorage(ctx, options)
	})
}
