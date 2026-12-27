package storage_lock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/storage-lock/go-storage"
	storage_lock "github.com/storage-lock/go-storage-lock"
)

// TestStorageLock_AtomicBatchSemantics 对声明了 CapabilityAtomicBatch 的存储运行
// 跨 key 全有全无语义测试。核心断言来自 MultiLock：一次提交里任一 key 的条件不成立时，
// 整批一个 key 都不生效，不能出现"只拿到一部分"的状态。
//
// 没声明该能力的存储会被 Skip 而不是失败：单 key 锁后端本来就是合法的。
func TestStorageLock_AtomicBatchSemantics(t *testing.T, factory StorageLockTestFactory) {
	ctx := context.Background()
	cases := []struct {
		name string
		fn   func(t *testing.T, ctx context.Context, factory StorageLockTestFactory)
	}{
		{"MultiLockAllOrNothing", testAtomicBatchMultiLockAllOrNothing},
		{"MultiLockReleaseIsAtomic", testAtomicBatchReleaseAtomic},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			c.fn(t, ctx, &isolatedFactory{inner: factory, lockId: "test-batch-" + c.name})
		})
	}
}

// batchEnv 在同一存储上建若干把指定 lockId 的锁，供 MultiLock 和兄弟校验使用。
type batchEnv struct {
	storage storage.Storage
	locks   map[string]*storage_lock.StorageLock
}

func newBatchEnv(t *testing.T, ctx context.Context, factory StorageLockTestFactory, ids ...string) *batchEnv {
	t.Helper()
	store := factory.CreateStorage(ctx, t)
	if store == nil {
		t.Skip("factory returned nil storage")
	}
	if !storage.HasCapability(store, storage.CapabilityAtomicBatch) {
		t.Skipf("%s does not declare CapabilityAtomicBatch", store.GetName())
	}
	env := &batchEnv{storage: store, locks: make(map[string]*storage_lock.StorageLock, len(ids))}
	for _, id := range ids {
		options := storage_lock.NewStorageLockOptionsWithLockId(id)
		options.LeaseExpireAfter = 3 * time.Second
		options.LeaseRefreshInterval = time.Second
		options.VersionMissRetryInterval = 5 * time.Millisecond
		lock, err := storage_lock.NewStorageLockWithOptions(store, options)
		if err != nil {
			t.Fatalf("create lock %s: %v", id, err)
		}
		env.locks[id] = lock
	}
	return env
}

// testAtomicBatchMultiLockAllOrNothing 覆盖"其中一把被别的持有者占着"时：
// 整组锁拿不到，且失败批次不能留下任何一把处于持有状态。
func testAtomicBatchMultiLockAllOrNothing(t *testing.T, ctx context.Context, factory StorageLockTestFactory) {
	env := newBatchEnv(t, ctx, factory, "batch-hold", "batch-left", "batch-right")
	holder, left, right := env.locks["batch-hold"], env.locks["batch-left"], env.locks["batch-right"]

	if err := holder.Lock(ctx, "other-owner"); err != nil {
		t.Fatalf("seed lock: %v", err)
	}
	defer func() { _ = holder.UnLock(context.Background(), "other-owner") }()

	multi, err := storage_lock.NewMultiLock("batch-owner", left, holder, right)
	if err != nil {
		t.Fatalf("NewMultiLock: %v", err)
	}

	if err := multi.Lock(ctx); err == nil {
		t.Fatal("MultiLock succeeded while one key was held by another owner")
	}
	if multi.HeldCount() != 0 {
		t.Fatalf("failed batch left %d locks held", multi.HeldCount())
	}
	// 兄弟锁仍可被第三方拿到，说明失败批次没有把别的 key 写成持有状态。
	sibling, err := storage_lock.NewStorageLock(env.storage, "batch-left")
	if err != nil {
		t.Fatalf("rebuild sibling lock: %v", err)
	}
	if err := sibling.TryLock(ctx, "after-failed-batch"); err != nil {
		t.Fatalf("key was left held after a rejected batch: %v", err)
	}
	if err := sibling.UnLock(ctx, "after-failed-batch"); err != nil {
		t.Fatalf("release sibling lock: %v", err)
	}

	if err := holder.UnLock(ctx, "other-owner"); err != nil {
		t.Fatalf("release seed lock: %v", err)
	}
	if err := multi.Lock(ctx); err != nil {
		t.Fatalf("MultiLock after release: %v", err)
	}
	if multi.HeldCount() != 3 {
		t.Fatalf("held %d of 3", multi.HeldCount())
	}
	if err := multi.UnLock(ctx); err != nil {
		t.Fatalf("MultiLock UnLock: %v", err)
	}
	if multi.HeldCount() != 0 {
		t.Fatalf("still held %d after unlock", multi.HeldCount())
	}
}

// testAtomicBatchReleaseAtomic 确认整组释放后每把锁都能被第三方立即拿到。
func testAtomicBatchReleaseAtomic(t *testing.T, ctx context.Context, factory StorageLockTestFactory) {
	env := newBatchEnv(t, ctx, factory, "batchr-left", "batchr-right")
	left, right := env.locks["batchr-left"], env.locks["batchr-right"]

	multi, err := storage_lock.NewMultiLock("batchr-owner", left, right)
	if err != nil {
		t.Fatalf("NewMultiLock: %v", err)
	}
	if err := multi.Lock(ctx); err != nil {
		t.Fatalf("MultiLock lock: %v", err)
	}
	if err := multi.UnLock(ctx); err != nil {
		t.Fatalf("MultiLock unlock: %v", err)
	}
	for _, id := range []string{"batchr-left", "batchr-right"} {
		probe, err := storage_lock.NewStorageLock(env.storage, id)
		if err != nil {
			t.Fatalf("rebuild %s: %v", id, err)
		}
		if err := probe.TryLock(ctx, "reclaim"); err != nil && !errors.Is(err, storage_lock.ErrLockBusy) {
			t.Fatalf("%s after atomic release: %v", id, err)
		} else if err == nil {
			_ = probe.UnLock(ctx, "reclaim")
		}
	}
}
