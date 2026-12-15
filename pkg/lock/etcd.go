package lock

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
)

const (
	// etcdSessionTTL 是锁租约的存活时间（秒）：持有者进程退出后锁最迟在该时间后自动释放
	etcdSessionTTL    = 30
	etcdUnlockTimeout = 5 * time.Second
)

// Etcd 是基于 etcd 的分布式锁，多个服务实例之间互斥。
type Etcd struct {
	client *clientv3.Client
	prefix string
}

// NewEtcd 创建 etcd 锁；prefix 为锁键前缀，如 "/bkenv/locks/"。
func NewEtcd(client *clientv3.Client, prefix string) *Etcd {
	return &Etcd{client: client, prefix: prefix}
}

// Lock 实现 Locker：每次加锁使用独立租约，ctx 结束时停止等待并撤销租约。
func (e *Etcd) Lock(ctx context.Context, key string) (func(), error) {
	session, err := concurrency.NewSession(e.client, concurrency.WithTTL(etcdSessionTTL), concurrency.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("create etcd lock session: %w", err)
	}
	mutex := concurrency.NewMutex(session, e.prefix+key)
	if err := mutex.Lock(ctx); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("acquire etcd lock %s: %w", key, err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), etcdUnlockTimeout)
			defer cancel()
			_ = mutex.Unlock(unlockCtx)
			_ = session.Close()
		})
	}, nil
}

// TryLock 实现 TryLocker：非阻塞尝试获取 etcd 分布式锁；已被其他实例持有时返回 acquired=false。
func (e *Etcd) TryLock(ctx context.Context, key string) (func(), bool, error) {
	session, err := concurrency.NewSession(e.client, concurrency.WithTTL(etcdSessionTTL), concurrency.WithContext(ctx))
	if err != nil {
		return nil, false, fmt.Errorf("create etcd lock session: %w", err)
	}
	mutex := concurrency.NewMutex(session, e.prefix+key)
	if err := mutex.TryLock(ctx); err != nil {
		_ = session.Close()
		if errors.Is(err, concurrency.ErrLocked) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("try acquire etcd lock %s: %w", key, err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), etcdUnlockTimeout)
			defer cancel()
			_ = mutex.Unlock(unlockCtx)
			_ = session.Close()
		})
	}, true, nil
}
