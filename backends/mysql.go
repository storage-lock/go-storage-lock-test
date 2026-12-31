//go:build storage_lock_mysql

package backends

import (
	"context"
	"os"

	mysql_storage "github.com/storage-lock/go-mysql-storage"
	"github.com/storage-lock/go-storage"
	framework "github.com/storage-lock/go-storage-lock-test"
)

func init() {
	framework.RegisterBackend("mysql", func(ctx context.Context) (storage.Storage, error) {
		dsn, err := framework.BackendFromEnv("STORAGE_LOCK_MYSQL_DSN")
		if err != nil {
			return nil, err
		}
		manager := mysql_storage.NewMysqlConnectionManagerFromDsn(dsn)
		options := mysql_storage.NewMysqlStorageOptions().SetConnectionManager(manager)
		// 语义套件里的 lock id 是写死的常量，两个测试进程共用同一张表会互相抢同一批 key
		// （实测 ManualRenewalExtendsLease / LostLeaseCancelsWork 失败，见
		// docs/ops/SEMANTICS_MATRIX.md 第六节）。要并行跑多套件时，用这个环境变量给每个
		// 进程指定独立表名即可完全隔离；不设置时沿用默认表名，行为不变。
		if table := os.Getenv("STORAGE_LOCK_MYSQL_TABLE"); table != "" {
			options.SetTableName(table)
		}
		return mysql_storage.NewMysqlStorage(ctx, options)
	})
}
