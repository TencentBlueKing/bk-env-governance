// Package variable provides variable management handlers.
package variable

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/variable"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles variable gRPC requests.
type Handler struct {
	svc *Service
}

// NewHandler creates a new variable handler.
func NewHandler(
	store variable.VariableStore,
	historyStore variable.VariableHistoryStore,
	encryption crypto.EncryptionService,
) *Handler {
	return &Handler{svc: NewService(store, historyStore, encryption)}
}

// CreateVariable creates a variable.
func (h *Handler) CreateVariable(
	ctx context.Context,
	req *pb.CreateVariableRequest,
	rsp *pb.CreateVariableResponse,
) error {
	result, err := h.svc.CreateVariable(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetVariable gets a variable.
func (h *Handler) GetVariable(
	ctx context.Context,
	req *pb.GetVariableRequest,
	rsp *pb.GetVariableResponse,
) error {
	result, err := h.svc.GetVariable(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateVariable updates a variable.
func (h *Handler) UpdateVariable(
	ctx context.Context,
	req *pb.UpdateVariableRequest,
	rsp *pb.UpdateVariableResponse,
) error {
	result, err := h.svc.UpdateVariable(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteVariable deletes a variable.
func (h *Handler) DeleteVariable(
	ctx context.Context,
	req *pb.DeleteVariableRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteVariable(ctx, req)
}

// ListVariables lists variables.
func (h *Handler) ListVariables(
	ctx context.Context,
	req *pb.ListVariablesRequest,
	rsp *pb.ListVariablesResponse,
) error {
	result, err := h.svc.ListVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchCreateVariables creates variables in batch.
func (h *Handler) BatchCreateVariables(
	ctx context.Context,
	req *pb.BatchCreateVariablesRequest,
	rsp *pb.BatchCreateVariablesResponse,
) error {
	result, err := h.svc.BatchCreateVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchUpdateVariables updates variables in batch.
func (h *Handler) BatchUpdateVariables(
	ctx context.Context,
	req *pb.BatchUpdateVariablesRequest,
	rsp *pb.BatchUpdateVariablesResponse,
) error {
	result, err := h.svc.BatchUpdateVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchDeleteVariables deletes variables in batch.
func (h *Handler) BatchDeleteVariables(
	ctx context.Context,
	req *pb.BatchDeleteVariablesRequest,
	rsp *pb.BatchDeleteVariablesResponse,
) error {
	result, err := h.svc.BatchDeleteVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ResolveVariables resolves variable values.
func (h *Handler) ResolveVariables(
	ctx context.Context,
	req *pb.ResolveVariablesRequest,
	rsp *pb.ResolveVariablesResponse,
) error {
	result, err := h.svc.ResolveVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RenderTemplate renders a template with variables.
func (h *Handler) RenderTemplate(
	ctx context.Context,
	req *pb.RenderTemplateRequest,
	rsp *pb.RenderTemplateResponse,
) error {
	result, err := h.svc.RenderTemplate(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ValidateVariable validates a variable payload.
func (h *Handler) ValidateVariable(
	ctx context.Context,
	req *pb.ValidateVariableRequest,
	rsp *pb.ValidateVariableResponse,
) error {
	result, err := h.svc.ValidateVariable(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ExportVariables exports variables.
func (h *Handler) ExportVariables(
	ctx context.Context,
	req *pb.ExportVariablesRequest,
	rsp *pb.ExportVariablesResponse,
) error {
	result, err := h.svc.ExportVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ImportVariables imports variables.
func (h *Handler) ImportVariables(
	ctx context.Context,
	req *pb.ImportVariablesRequest,
	rsp *pb.ImportVariablesResponse,
) error {
	result, err := h.svc.ImportVariables(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetVariableHistory gets variable history records.
func (h *Handler) GetVariableHistory(
	ctx context.Context,
	req *pb.GetVariableHistoryRequest,
	rsp *pb.GetVariableHistoryResponse,
) error {
	result, err := h.svc.GetVariableHistory(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RollbackVariable rolls a variable back to a target version.
func (h *Handler) RollbackVariable(
	ctx context.Context,
	req *pb.RollbackVariableRequest,
	rsp *pb.RollbackVariableResponse,
) error {
	result, err := h.svc.RollbackVariable(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetSecretValue gets the decrypted secret value.
func (h *Handler) GetSecretValue(
	ctx context.Context,
	req *pb.GetSecretValueRequest,
	rsp *pb.GetSecretValueResponse,
) error {
	result, err := h.svc.GetSecretValue(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RotateEncryptionKey rotates the encryption key for variables.
func (h *Handler) RotateEncryptionKey(
	ctx context.Context,
	req *pb.RotateEncryptionKeyRequest,
	rsp *pb.RotateEncryptionKeyResponse,
) error {
	result, err := h.svc.RotateEncryptionKey(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
