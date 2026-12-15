// Package lock 提供按键互斥的锁，用于串行化对同一外部资源（如同一台 CLB）的操作。
package lock

import (
	"context"
	"sync"
)

// Locker 按键加互斥锁。
type Locker interface {
	// Lock 阻塞直至获得 key 的锁或 ctx 结束；获得锁后必须调用返回的 unlock，重复调用无副作用。
	Lock(ctx context.Context, key string) (unlock func(), err error)
}

// TryLocker 支持非阻塞尝试加锁的互斥锁，适用于同一时刻只允许一个操作运行的场景。
type TryLocker interface {
	// TryLock 非阻塞尝试获取 key 的锁；acquired=true 时必须调用返回的 unlock。
	TryLock(ctx context.Context, key string) (unlock func(), acquired bool, err error)
}

// Local 是进程内实现，仅适用于单实例部署与测试。
type Local struct {
	mu    sync.Mutex
	slots map[string]chan struct{}
}

// NewLocal 创建进程内锁。
func NewLocal() *Local {
	return &Local{slots: map[string]chan struct{}{}}
}

// Lock 实现 Locker。
func (l *Local) Lock(ctx context.Context, key string) (func(), error) {
	slot := l.slot(key)
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	var once sync.Once
	return func() { once.Do(func() { <-slot }) }, nil
}

// TryLock 实现 TryLocker：非阻塞尝试获取锁，已被占用时立即返回 acquired=false。
func (l *Local) TryLock(_ context.Context, key string) (func(), bool, error) {
	slot := l.slot(key)
	select {
	case slot <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-slot }) }, true, nil
	default:
		return nil, false, nil
	}
}

func (l *Local) slot(key string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	slot, ok := l.slots[key]
	if !ok {
		slot = make(chan struct{}, 1)
		l.slots[key] = slot
	}
	return slot
}
