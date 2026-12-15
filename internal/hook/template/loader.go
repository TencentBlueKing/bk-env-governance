package template

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// LoadDirectory loads all YAML hook templates from a directory into the registry.
func LoadDirectory(registry *Registry, dir string) error {
	if registry == nil {
		return fmt.Errorf("hook template registry is required")
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return err
	}
	for _, file := range files {
		tpl, err := LoadFile(file)
		if err != nil {
			return err
		}
		if tpl.ComponentType == "" {
			if err := registry.Register(tpl); err != nil {
				return err
			}
			continue
		}
		if err := registry.RegisterForComponent(tpl.ComponentType, tpl); err != nil {
			return err
		}
	}
	return nil
}

// LoadFile parses a single hook template YAML file.
func LoadFile(path string) (model.HookTemplate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.HookTemplate{}, err
	}

	var tpl model.HookTemplate
	if err := yaml.Unmarshal(data, &tpl); err != nil {
		return model.HookTemplate{}, fmt.Errorf("parse hook template %s: %w", path, err)
	}
	if err := Validate(tpl); err != nil {
		return model.HookTemplate{}, fmt.Errorf("validate hook template %s: %w", path, err)
	}
	return tpl, nil
}
