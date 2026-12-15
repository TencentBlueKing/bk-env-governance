// Package registry provides service discovery using etcd.
package registry

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"

	"go-micro.dev/v5/registry"
	"go-micro.dev/v5/registry/etcd"
	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

// NewRegistry creates a new service registry based on configuration
func NewRegistry(cfg *config.RegistryConfig, logger log.Logger) (registry.Registry, error) {
	switch cfg.Type {
	case "etcd":
		return newEtcdRegistry(&cfg.Etcd, logger)
	default:
		return nil, fmt.Errorf("unsupported registry type: %s", cfg.Type)
	}
}

// NewEtcdClient 按注册中心的 etcd 配置创建 etcd v3 客户端，供分布式锁等能力复用同一套 etcd。
func NewEtcdClient(cfg *config.EtcdConfig) (*clientv3.Client, error) {
	clientCfg := clientv3.Config{
		Endpoints:   etcdAddrs(cfg),
		DialTimeout: cfg.DialTimeout,
		Username:    cfg.Username,
		Password:    cfg.Password,
	}
	if cfg.ClientTLS.CAFile != "" || cfg.ClientTLS.CertFile != "" {
		tlsConfig, err := newTLSConfig(&cfg.ClientTLS)
		if err != nil {
			return nil, fmt.Errorf("failed to create TLS config: %w", err)
		}
		clientCfg.TLS = tlsConfig
	}
	return clientv3.New(clientCfg)
}

// etcdAddrs 剥离 endpoint 的协议头，只保留 host:port。
// go-micro 的 etcd registry 内部用 net.SplitHostPort/JoinHostPort 处理地址，
// 当 endpoint 含 http:// 协议头时会因 host 中带冒号而被 JoinHostPort 错误地加方括号，导致 etcd v3 client 解析失败。
func etcdAddrs(cfg *config.EtcdConfig) []string {
	addrs := make([]string, 0, len(cfg.Endpoints))
	for _, ep := range cfg.Endpoints {
		ep = strings.TrimPrefix(ep, "http://")
		ep = strings.TrimPrefix(ep, "https://")
		if ep != "" {
			addrs = append(addrs, ep)
		}
	}
	return addrs
}

// newEtcdRegistry creates a new etcd registry
func newEtcdRegistry(cfg *config.EtcdConfig, logger log.Logger) (registry.Registry, error) {
	addrs := etcdAddrs(cfg)

	opts := []registry.Option{
		registry.Addrs(addrs...),
		registry.Timeout(cfg.DialTimeout),
	}

	// Configure authentication if provided
	if cfg.Username != "" && cfg.Password != "" {
		opts = append(opts, etcd.Auth(cfg.Username, cfg.Password))
	}

	// Configure TLS if provided
	if cfg.ClientTLS.CAFile != "" || cfg.ClientTLS.CertFile != "" {
		tlsConfig, err := newTLSConfig(&cfg.ClientTLS)
		if err != nil {
			return nil, fmt.Errorf("failed to create TLS config: %w", err)
		}
		opts = append(opts, registry.TLSConfig(tlsConfig))
	}

	reg := etcd.NewEtcdRegistry(opts...)

	logger.Info("etcd registry initialized",
		log.Any("endpoints", cfg.Endpoints),
	)

	return reg, nil
}

// newTLSConfig creates a TLS configuration from client TLS settings
func newTLSConfig(cfg *config.ClientTLS) (*tls.Config, error) {
	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	// Load CA certificate if provided
	if cfg.CAFile != "" {
		caCert, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA file: %w", err)
		}

		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("failed to parse CA certificate")
		}
		tlsConfig.RootCAs = caCertPool
	}

	// Load client certificate if provided
	if cfg.CertFile != "" && cfg.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	return tlsConfig, nil
}

// ServiceName returns the fully qualified service name
func ServiceName(name string) string {
	return fmt.Sprintf("%s.bkenv.tencent.com", name)
}
