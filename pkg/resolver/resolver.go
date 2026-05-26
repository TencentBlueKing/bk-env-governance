// Package resolver provides a gRPC resolver that uses go-micro registry for service discovery.
package resolver

import (
	"time"

	"go-micro.dev/v5/registry"
	"google.golang.org/grpc/resolver"

	"github.com/Tencent/bk-env-governance/pkg/log"
)

const (
	// Scheme is the resolver scheme for registry-based resolution.
	Scheme = "registry"
)

// Builder implements the gRPC resolver.Builder interface.
type Builder struct {
	registry registry.Registry
	logger   log.Logger
}

// NewBuilder creates a new resolver builder with the given registry.
func NewBuilder(reg registry.Registry, logger log.Logger) *Builder {
	return &Builder{
		registry: reg,
		logger:   logger,
	}
}

// Build creates a new resolver for the given target.
func (b *Builder) Build(
	target resolver.Target,
	cc resolver.ClientConn,
	opts resolver.BuildOptions,
) (resolver.Resolver, error) {
	serviceName := target.Endpoint()
	if serviceName == "" {
		serviceName = target.URL.Host
	}

	b.logger.Info("building resolver for service",
		log.String("service", serviceName),
	)

	r := &registryResolver{
		registry:    b.registry,
		logger:      b.logger,
		cc:          cc,
		serviceName: serviceName,
		done:        make(chan struct{}),
	}

	// Initial resolve
	r.resolve()

	// Start watching for updates
	go r.watch()

	return r, nil
}

// Scheme returns the resolver scheme.
func (b *Builder) Scheme() string {
	return Scheme
}

// registryResolver implements the gRPC resolver.Resolver interface.
type registryResolver struct {
	registry    registry.Registry
	logger      log.Logger
	cc          resolver.ClientConn
	serviceName string
	done        chan struct{}
}

// resolve queries the registry and updates the ClientConn with new addresses.
func (r *registryResolver) resolve() {
	services, err := r.registry.GetService(r.serviceName)
	if err != nil {
		r.logger.Warn("failed to get service from registry",
			log.String("service", r.serviceName),
			log.Error(err),
		)
		return
	}

	var addrs []resolver.Address
	for _, service := range services {
		for _, node := range service.Nodes {
			addrs = append(addrs, resolver.Address{
				Addr:       node.Address,
				ServerName: r.serviceName,
			})
			r.logger.Debug("discovered service node",
				log.String("service", r.serviceName),
				log.String("address", node.Address),
				log.String("node_id", node.Id),
			)
		}
	}

	if len(addrs) > 0 {
		r.logger.Info("updating resolver addresses",
			log.String("service", r.serviceName),
			log.Int("count", len(addrs)),
		)
		err := r.cc.UpdateState(resolver.State{Addresses: addrs})
		if err != nil {
			r.logger.Error("failed to update resolver state",
				log.String("service", r.serviceName),
				log.Error(err),
			)
		}
	} else {
		r.logger.Warn("no addresses found for service",
			log.String("service", r.serviceName),
		)
	}
}

// watch periodically resolves the service to detect changes.
func (r *registryResolver) watch() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.done:
			return
		case <-ticker.C:
			r.resolve()
		}
	}
}

// ResolveNow triggers an immediate resolution.
func (r *registryResolver) ResolveNow(opts resolver.ResolveNowOptions) {
	r.resolve()
}

// Close closes the resolver.
func (r *registryResolver) Close() {
	close(r.done)
}

// RegisterBuilder registers the resolver builder with gRPC.
func RegisterBuilder(reg registry.Registry, logger log.Logger) {
	builder := NewBuilder(reg, logger)
	resolver.Register(builder)
	logger.Info("registered registry resolver", log.String("scheme", Scheme))
}

// BuildTarget builds a target string for the given service name.
func BuildTarget(serviceName string) string {
	return Scheme + ":///" + serviceName
}
