package setup

import (
	"errors"
	"net"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListenAllInterfaces_SkipsPortHeldOnLoopback(t *testing.T) {
	// 测试场景：macOS 上首次分配到的端口已被其他进程在 127.0.0.1 上监听
	// 预期结果：换端口重试并返回可用监听，被拒的监听全部关闭
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS 允许通配地址与 127.0.0.1 同端口并存")
	}
	held, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })
	heldPort := held.Addr().(*net.TCPAddr).Port

	var first net.Listener
	orig := netListen
	t.Cleanup(func() { netListen = orig })
	netListen = func(network, addr string) (net.Listener, error) {
		if addr == "0.0.0.0:0" && first == nil {
			first, err = orig(network, net.JoinHostPort("0.0.0.0", strconv.Itoa(heldPort)))
			return first, err
		}
		return orig(network, addr)
	}

	ln, err := listenAllInterfaces()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	assert.NotEqual(t, heldPort, ln.Addr().(*net.TCPAddr).Port)
	require.NotNil(t, first)
	_, acceptErr := first.Accept()
	assert.True(t, errors.Is(acceptErr, net.ErrClosed), "被拒的监听应已关闭")
}

func TestListenAllInterfaces_ReturnsListenError(t *testing.T) {
	// 测试场景：监听本身失败
	// 预期结果：原样返回错误
	orig := netListen
	t.Cleanup(func() { netListen = orig })
	want := errors.New("boom")
	netListen = func(string, string) (net.Listener, error) { return nil, want }

	_, err := listenAllInterfaces()
	assert.ErrorIs(t, err, want)
}
