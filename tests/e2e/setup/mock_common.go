// Package setup provides environment bootstrap helpers for E2E tests.
package setup

import (
	"fmt"
	"net"
	"runtime"
	"strconv"
	"strings"
)

// loopbackURL rewrites a mock server's base URL so host-side HTTP clients
// dial it via 127.0.0.1 instead of 0.0.0.0 / [::].
//
// Mock servers bind 0.0.0.0 so Docker containers can reach them via
// host.docker.internal, but dialing 0.0.0.0 / [::] directly from the host on
// macOS can hairpin through a corporate proxy (502/503) instead of reaching
// the mock. Local processes (e.g. platform-plugin) and test clients should
// use this loopback form.
func loopbackURL(rawURL string) string {
	u := strings.Replace(rawURL, "://0.0.0.0:", "://127.0.0.1:", 1)
	u = strings.Replace(u, "://[::]:", "://127.0.0.1:", 1)
	return u
}

// maxListenAttempts 换端口重试上限。
const maxListenAttempts = 20

// netListen 便于单测替换。
var netListen = net.Listen

// listenAllInterfaces 在 0.0.0.0 的随机端口监听（供 Docker 经 host.docker.internal 访问）。
// macOS 允许通配地址绑定其他进程已在 127.0.0.1 上监听的端口（如 ssh 端口转发），
// 此时经 loopbackURL 访问会连到那个进程（EOF / 401 串扰），故 127.0.0.1 同端口已被占用时换端口重试；
// 被拒的监听保持到选定端口后再关闭，避免内核再次分配同一端口。Linux 不允许这种绑定，无需探测。
func listenAllInterfaces() (net.Listener, error) {
	var rejected []net.Listener
	defer func() {
		for _, ln := range rejected {
			_ = ln.Close()
		}
	}()
	for attempt := 0; attempt < maxListenAttempts; attempt++ {
		ln, err := netListen("tcp", "0.0.0.0:0")
		if err != nil || runtime.GOOS != "darwin" {
			return ln, err
		}
		port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		probe, err := netListen("tcp", net.JoinHostPort("127.0.0.1", port))
		if err == nil {
			_ = probe.Close()
			return ln, nil
		}
		rejected = append(rejected, ln)
	}
	return nil, fmt.Errorf("连续 %d 次分配到的端口均已被其他进程在 127.0.0.1 上监听", maxListenAttempts)
}
