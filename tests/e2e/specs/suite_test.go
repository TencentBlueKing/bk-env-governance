// Package specs_test provides package functionality.
package specs_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

func TestE2ESpecs(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Backend E2E Suite")
}

var _ = BeforeSuite(func() {
	Expect(e2e.StartEnv()).To(Succeed())
})

var _ = AfterSuite(func() {
	Expect(e2e.StopEnv()).To(Succeed())
})
