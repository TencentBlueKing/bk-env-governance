// Package testctx adapts Ginkgo to the testing-like API used by E2E specs.
package testctx

import ginkgo "github.com/onsi/ginkgo/v2"

// T is a Ginkgo-backed testing context that mimics the subset of testing.T used
// by the migrated E2E cases, including inline subtests via Run.
type T interface {
	ginkgo.FullGinkgoTInterface
	Run(name string, fn func(T)) bool
}

type ginkgoT struct {
	ginkgo.FullGinkgoTInterface
}

// New returns a testing-compatible context for executing legacy E2E bodies
// inside a Ginkgo spec.
func New() T {
	return &ginkgoT{FullGinkgoTInterface: ginkgo.GinkgoT()}
}

// Cleanup maps testing.T-style cleanup onto Ginkgo's DeferCleanup so resources
// are released through the same lifecycle as native Ginkgo setup nodes.
func (t *ginkgoT) Cleanup(fn func()) {
	t.Helper()
	t.DeferCleanup(fn)
}

func (t *ginkgoT) Run(name string, fn func(T)) bool {
	t.Helper()
	ginkgo.By(name)
	fn(&ginkgoT{FullGinkgoTInterface: ginkgo.GinkgoT()})
	return !t.Failed()
}
