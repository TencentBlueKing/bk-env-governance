// Package testutil provides package functionality.
package testutil

import (
	"fmt"
	"sync/atomic"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

var fixtureCounter uint64

func nextIDSuffix() uint64 {
	return atomic.AddUint64(&fixtureCounter, 1)
}

// SpaceFixture builds Space test data with sensible defaults.
type SpaceFixture struct {
	space model.Space
}

// NewSpaceFixture returns a new SpaceFixture with default values.
func NewSpaceFixture() *SpaceFixture {
	n := nextIDSuffix()
	return &SpaceFixture{
		space: model.Space{
			SpaceID:     fmt.Sprintf("space-test-%d", n),
			Name:        fmt.Sprintf("test-space-%d", n),
			DisplayName: "",
			Status:      model.StatusActive,
			Owner:       "test-user",
		},
	}
}

// WithName sets the space name.
func (f *SpaceFixture) WithName(name string) *SpaceFixture {
	f.space.Name = name
	return f
}

// WithOwner sets the space owner.
func (f *SpaceFixture) WithOwner(owner string) *SpaceFixture {
	f.space.Owner = owner
	return f
}

// WithDisplayName sets the space display name.
func (f *SpaceFixture) WithDisplayName(displayName string) *SpaceFixture {
	f.space.DisplayName = displayName
	return f
}

// Build returns the built Space.
func (f *SpaceFixture) Build() *model.Space {
	s := f.space
	return &s
}

// EnvironmentFixture builds Environment test data with sensible defaults.
type EnvironmentFixture struct {
	env model.Environment
}

// NewEnvironmentFixture returns a new EnvironmentFixture with default values.
func NewEnvironmentFixture() *EnvironmentFixture {
	n := nextIDSuffix()
	return &EnvironmentFixture{
		env: model.Environment{
			EnvironmentID: fmt.Sprintf("env-test-%d", n),
			SpaceID:       "space-test-default",
			Name:          fmt.Sprintf("test-env-%d", n),
			Status:        model.StatusUndeployed,
		},
	}
}

// WithSpaceID sets the environment space ID.
func (f *EnvironmentFixture) WithSpaceID(spaceID string) *EnvironmentFixture {
	f.env.SpaceID = spaceID
	return f
}

// WithName sets the environment name.
func (f *EnvironmentFixture) WithName(name string) *EnvironmentFixture {
	f.env.Name = name
	return f
}

// WithStatus sets the environment status.
func (f *EnvironmentFixture) WithStatus(status string) *EnvironmentFixture {
	f.env.Status = status
	return f
}

// Build returns the built Environment.
func (f *EnvironmentFixture) Build() *model.Environment {
	e := f.env
	return &e
}

// ComponentFixture builds ComponentInstance test data with sensible defaults.
type ComponentFixture struct {
	comp model.ComponentInstance
}

// NewComponentFixture returns a new ComponentFixture with default values.
func NewComponentFixture() *ComponentFixture {
	n := nextIDSuffix()
	return &ComponentFixture{
		comp: model.ComponentInstance{
			ComponentID: fmt.Sprintf("comp-test-%d", n),
			SpaceID:     "space-test-default",
			Name:        fmt.Sprintf("test-comp-%d", n),
		},
	}
}

// WithSpaceID sets the component space ID.
func (f *ComponentFixture) WithSpaceID(spaceID string) *ComponentFixture {
	f.comp.SpaceID = spaceID
	return f
}

// WithEnvironmentID sets the component environment ID.
func (f *ComponentFixture) WithEnvironmentID(envID *uint64) *ComponentFixture {
	f.comp.EnvironmentID = envID
	return f
}

// WithName sets the component name.
func (f *ComponentFixture) WithName(name string) *ComponentFixture {
	f.comp.Name = name
	return f
}

// Build returns the built ComponentInstance.
func (f *ComponentFixture) Build() *model.ComponentInstance {
	c := f.comp
	return &c
}
