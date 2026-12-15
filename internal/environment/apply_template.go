package environment

import (
	"context"
	"fmt"
	"strconv"

	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type applyInfrastructureError struct {
	err error
}

func (err *applyInfrastructureError) Error() string {
	return err.err.Error()
}

func (err *applyInfrastructureError) Unwrap() error {
	return err.err
}

func newApplyInfrastructureError(format string, args ...any) error {
	return &applyInfrastructureError{err: fmt.Errorf(format, args...)}
}

func resolveApplyTemplate(
	ctx context.Context,
	store componentStore.ComponentTemplateStore,
	spaceID, provider, name string,
) (*model.ComponentTemplate, error) {
	if store == nil {
		return nil, newApplyInfrastructureError("component template store is not configured")
	}
	candidates, err := store.ListTemplateCandidates(ctx, spaceID, provider, name)
	if err != nil {
		return nil, newApplyInfrastructureError("query space template candidates: %w", err)
	}
	layer := "space"
	if len(candidates) == 0 {
		candidates, err = store.ListTemplateCandidates(ctx, "", provider, name)
		if err != nil {
			return nil, newApplyInfrastructureError("query public template candidates: %w", err)
		}
		layer = "public"
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf(
			"%s template %s/%s not found",
			layer, quoteApplyIdentity(provider), quoteApplyIdentity(name),
		)
	}
	if len(candidates) != 1 {
		return nil, fmt.Errorf(
			"%s template %s/%s is ambiguous (%d candidates)",
			layer, quoteApplyIdentity(provider), quoteApplyIdentity(name), len(candidates),
		)
	}
	// deprecated 模板仍允许存量实例被解析（查看/修改/删除）；
	// 是否允许新建由 resolveApplyTemplates 结合已有实例统一判定。
	if !candidates[0].SupportsExistingInstance() {
		return nil, fmt.Errorf(
			"%s template %s/%s is not enabled and published",
			layer, quoteApplyIdentity(provider), quoteApplyIdentity(name),
		)
	}
	return candidates[0], nil
}

func quoteApplyIdentity(value string) string {
	// Quote（而非 QuoteToASCII）：转义控制/不可打印字符，保留可读中文等 UTF-8。
	return strconv.Quote(value)
}
