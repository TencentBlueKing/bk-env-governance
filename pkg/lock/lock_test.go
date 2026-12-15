package lock

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalLocker_SerializesSameKey(t *testing.T) {
	l := NewLocal()
	ctx := context.Background()

	unlock, err := l.Lock(ctx, "host/cmp-clb")
	require.NoError(t, err)

	acquired := make(chan struct{})
	go func() {
		unlockSecond, err := l.Lock(ctx, "host/cmp-clb")
		if err == nil {
			close(acquired)
			unlockSecond()
		}
	}()

	select {
	case <-acquired:
		t.Fatal("同一键的第二个持有者必须等待")
	case <-time.After(30 * time.Millisecond):
	}
	unlock()
	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("释放后等待者应获得锁")
	}
}

func TestLocalLocker_DifferentKeysIndependent(t *testing.T) {
	l := NewLocal()
	ctx := context.Background()

	unlockA, err := l.Lock(ctx, "host/a")
	require.NoError(t, err)
	defer unlockA()
	unlockB, err := l.Lock(ctx, "host/b")
	require.NoError(t, err)
	unlockB()
}

func TestLocalLocker_ContextCancelledWhileWaiting(t *testing.T) {
	l := NewLocal()
	unlock, err := l.Lock(context.Background(), "host/cmp-clb")
	require.NoError(t, err)
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = l.Lock(ctx, "host/cmp-clb")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestLocalLocker_UnlockIsIdempotent(t *testing.T) {
	l := NewLocal()
	unlock, err := l.Lock(context.Background(), "host/cmp-clb")
	require.NoError(t, err)
	unlock()
	unlock()

	again, err := l.Lock(context.Background(), "host/cmp-clb")
	require.NoError(t, err)
	again()
}

func TestLocalLocker_TryLock(t *testing.T) {
	l := NewLocal()
	ctx := context.Background()

	unlock, acquired, err := l.TryLock(ctx, "component-action/cmp-1")
	require.NoError(t, err)
	require.True(t, acquired)
	require.NotNil(t, unlock)

	// 已被持有时非阻塞立即返回 acquired=false
	unlock2, acquired2, err := l.TryLock(ctx, "component-action/cmp-1")
	require.NoError(t, err)
	assert.False(t, acquired2)
	assert.Nil(t, unlock2)

	// 不同键互不影响
	unlockOther, acquiredOther, err := l.TryLock(ctx, "component-action/cmp-2")
	require.NoError(t, err)
	assert.True(t, acquiredOther)
	unlockOther()

	// 幂等释放后可重新获取
	unlock()
	unlock()
	unlock3, acquired3, err := l.TryLock(ctx, "component-action/cmp-1")
	require.NoError(t, err)
	assert.True(t, acquired3)
	unlock3()
}
