//go:build storage_lock_memcache

package backends

import (
	"context"
	"strings"
	"time"

	memcache_storage "github.com/storage-lock/go-memcache-storage"
	"github.com/storage-lock/go-storage"
	framework "github.com/storage-lock/go-storage-lock-test"
)

// localTimeProvider 本地时间源：语义测试跑在无外网 NTP 的机器上，
// 默认的 ntp_time_provider 会让租约判定直接过期。
type localTimeProvider struct{}

func (p *localTimeProvider) GetTime(ctx context.Context) (time.Time, error) {
	return time.Now(), nil
}

func init() {
	framework.RegisterBackend("memcache", func(ctx context.Context) (storage.Storage, error) {
		servers, err := framework.BackendFromEnv("STORAGE_LOCK_MEMCACHE_SERVERS")
		if err != nil {
			return nil, err
		}
		return memcache_storage.NewMemcacheStorage(ctx, memcache_storage.NewMemcacheStorageOptionsWithServers(strings.Split(servers, ",")).
			SetTimeProvider(&localTimeProvider{}))
	})
}
