// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/shiningrush/fastflow/pkg/entity/run"

	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
)

func ensureShareDataDict(dagIns *entity.DagInstance) {
	if dagIns.ShareData == nil {
		dagIns.ShareData = &entity.ShareData{}
	}
	if dagIns.ShareData.Dict == nil {
		dagIns.ShareData.Dict = map[string]string{}
	}
}

func setShareDataAny(dagIns *entity.DagInstance, key string, value any) error {
	ensureShareDataDict(dagIns)
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal share data value: %w", err)
	}
	dagIns.ShareData.Set(key, string(raw))
	return nil
}

func ensureShareDataOperator(op run.ShareDataOperator) {
	if op == nil {
		return
	}
	if shareData, ok := op.(*entity.ShareData); ok {
		if shareData.Dict == nil {
			shareData.Dict = map[string]string{}
		}
	}
}

type legacyShareDataAdapter struct {
	op run.ShareDataOperator
}

func newLegacyShareDataAdapter(op run.ShareDataOperator) actionctx.ShareDataOperator {
	return &legacyShareDataAdapter{op: op}
}

func (a *legacyShareDataAdapter) Get(key string) (string, bool) {
	if a == nil || a.op == nil {
		return "", false
	}
	return a.op.Get(key)
}

func (a *legacyShareDataAdapter) GetString(key string) (string, bool) {
	return a.Get(key)
}

func (a *legacyShareDataAdapter) GetInt(key string) (int, bool) {
	raw, ok := a.Get(key)
	if !ok {
		return 0, false
	}
	num, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return num, true
}

func (a *legacyShareDataAdapter) Set(_ context.Context, key string, val interface{}) error {
	if a == nil || a.op == nil {
		return fmt.Errorf("share data operator is nil")
	}
	ensureShareDataOperator(a.op)
	switch v := val.(type) {
	case string:
		a.op.Set(key, v)
		return nil
	case []byte:
		a.op.Set(key, string(v))
		return nil
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("marshal share data value: %w", err)
		}
		a.op.Set(key, string(raw))
		return nil
	}
}

func (a *legacyShareDataAdapter) BatchSet(ctx context.Context, kv map[string]interface{}) error {
	for key, val := range kv {
		if err := a.Set(ctx, key, val); err != nil {
			return err
		}
	}
	return nil
}
