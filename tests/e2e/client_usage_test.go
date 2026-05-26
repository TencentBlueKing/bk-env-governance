// Package e2e provides package functionality.
package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecsUseDomainClientsInsteadOfDirectDoJSON(t *testing.T) {
	var offenders []string

	specsDir := filepath.Join("specs")
	if err := filepath.WalkDir(specsDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(content), ".DoJSON(") {
			offenders = append(offenders, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk specs: %v", err)
	}

	if len(offenders) > 0 {
		t.Fatalf("specs must call typed e2e clients instead of DoJSON directly: %s", strings.Join(offenders, ", "))
	}
}

func TestSpecsUseWhenContainersInsteadOfContext(t *testing.T) {
	var offenders []string

	specsDir := filepath.Join("specs")
	if err := filepath.WalkDir(specsDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Base(path) != "register.go" {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(content), "Context(") {
			offenders = append(offenders, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk specs: %v", err)
	}

	if len(offenders) > 0 {
		t.Fatalf(
			"spec register files must use Describe > When > It structure instead of Context: %s",
			strings.Join(offenders, ", "),
		)
	}
}
