// Package member provides package functionality.
package member

import (
	"context"

	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type fakeRoleStore struct {
	roles          map[string]*model.Role
	listErr        error
	getByCodeErr   error
	listByScopeErr error
}

func newFakeRoleStore() *fakeRoleStore {
	return &fakeRoleStore{roles: make(map[string]*model.Role)}
}

func (f *fakeRoleStore) seed(role *model.Role) {
	f.roles[role.Code] = role
}

func (f *fakeRoleStore) Create(_ context.Context, role *model.Role) error {
	f.roles[role.Code] = role
	return nil
}

func (f *fakeRoleStore) Get(_ context.Context, id uint64) (*model.Role, error) {
	for _, r := range f.roles {
		if r.ID == id {
			return r, nil
		}
	}
	return nil, nil
}

func (f *fakeRoleStore) GetByCode(_ context.Context, code string) (*model.Role, error) {
	if f.getByCodeErr != nil {
		return nil, f.getByCodeErr
	}
	return f.roles[code], nil
}

func (f *fakeRoleStore) Update(_ context.Context, role *model.Role) error {
	if role != nil {
		f.roles[role.Code] = role
	}
	return nil
}

func (f *fakeRoleStore) Delete(_ context.Context, _ uint64) error { return nil }

func (f *fakeRoleStore) List(_ context.Context, _ *memberstore.ListOptions) ([]*model.Role, int64, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	out := make([]*model.Role, 0, len(f.roles))
	for _, r := range f.roles {
		out = append(out, r)
	}
	return out, int64(len(out)), nil
}

func (f *fakeRoleStore) ListByScope(_ context.Context, scopeType string) ([]*model.Role, error) {
	if f.listByScopeErr != nil {
		return nil, f.listByScopeErr
	}
	var out []*model.Role
	for _, r := range f.roles {
		if r.ScopeType == scopeType {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRoleStore) Exists(_ context.Context, code string) (bool, error) {
	_, ok := f.roles[code]
	return ok, nil
}
