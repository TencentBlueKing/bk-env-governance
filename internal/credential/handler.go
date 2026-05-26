// Package credential provides credential management handlers.
package credential

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/credential"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles credential gRPC requests.
type Handler struct {
	svc *Service
}

// NewHandler creates a new credential handler.
func NewHandler(
	store credential.CredentialStore,
	typeStore credential.CredentialTypeStore,
	usageStore credential.CredentialUsageLogStore,
	encryption crypto.EncryptionService,
) *Handler {
	return &Handler{svc: NewService(store, typeStore, usageStore, encryption)}
}

// CheckCredentialDeletable checks whether a credential can be deleted.
func (h *Handler) CheckCredentialDeletable(
	ctx context.Context,
	req *pb.CheckCredentialDeletableRequest,
	rsp *pb.CheckCredentialDeletableResponse,
) error {
	result, err := h.svc.CheckCredentialDeletable(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CreateCredential creates a credential.
func (h *Handler) CreateCredential(
	ctx context.Context,
	req *pb.CreateCredentialRequest,
	rsp *pb.CreateCredentialResponse,
) error {
	result, err := h.svc.CreateCredential(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteCredential deletes a credential.
func (h *Handler) DeleteCredential(
	ctx context.Context,
	req *pb.DeleteCredentialRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteCredential(ctx, req)
}

// DisableCredential disables a credential.
func (h *Handler) DisableCredential(
	ctx context.Context,
	req *pb.DisableCredentialRequest,
	rsp *pb.DisableCredentialResponse,
) error {
	result, err := h.svc.DisableCredential(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// EnableCredential enables a credential.
func (h *Handler) EnableCredential(
	ctx context.Context,
	req *pb.EnableCredentialRequest,
	rsp *pb.EnableCredentialResponse,
) error {
	result, err := h.svc.EnableCredential(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetCredential gets a credential by identifier.
func (h *Handler) GetCredential(
	ctx context.Context,
	req *pb.GetCredentialRequest,
	rsp *pb.GetCredentialResponse,
) error {
	result, err := h.svc.GetCredential(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetCredentialData gets decrypted credential data.
func (h *Handler) GetCredentialData(
	ctx context.Context,
	req *pb.GetCredentialDataRequest,
	rsp *pb.GetCredentialDataResponse,
) error {
	result, err := h.svc.GetCredentialData(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetCredentialType gets a credential type definition.
func (h *Handler) GetCredentialType(
	ctx context.Context,
	req *pb.GetCredentialTypeRequest,
	rsp *pb.GetCredentialTypeResponse,
) error {
	result, err := h.svc.GetCredentialType(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListCredentialReferences lists references for a credential.
func (h *Handler) ListCredentialReferences(
	ctx context.Context,
	req *pb.ListCredentialReferencesRequest,
	rsp *pb.ListCredentialReferencesResponse,
) error {
	result, err := h.svc.ListCredentialReferences(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListCredentialTypes lists credential type definitions.
func (h *Handler) ListCredentialTypes(
	ctx context.Context,
	req *pb.ListCredentialTypesRequest,
	rsp *pb.ListCredentialTypesResponse,
) error {
	result, err := h.svc.ListCredentialTypes(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListCredentials lists credentials.
func (h *Handler) ListCredentials(
	ctx context.Context,
	req *pb.ListCredentialsRequest,
	rsp *pb.ListCredentialsResponse,
) error {
	result, err := h.svc.ListCredentials(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListPendingRotations lists pending credential rotations.
func (h *Handler) ListPendingRotations(
	ctx context.Context,
	req *pb.ListPendingRotationsRequest,
	rsp *pb.ListPendingRotationsResponse,
) error {
	result, err := h.svc.ListPendingRotations(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListUsageLogs lists credential usage logs.
func (h *Handler) ListUsageLogs(
	ctx context.Context,
	req *pb.ListUsageLogsRequest,
	rsp *pb.ListUsageLogsResponse,
) error {
	result, err := h.svc.ListUsageLogs(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RecordRotation records credential rotation information.
func (h *Handler) RecordRotation(
	ctx context.Context,
	req *pb.RecordRotationRequest,
	rsp *pb.RecordRotationResponse,
) error {
	result, err := h.svc.RecordRotation(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RecordUsage records credential usage.
func (h *Handler) RecordUsage(
	ctx context.Context,
	req *pb.RecordUsageRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.RecordUsage(ctx, req)
}

// UpdateCredential updates a credential.
func (h *Handler) UpdateCredential(
	ctx context.Context,
	req *pb.UpdateCredentialRequest,
	rsp *pb.UpdateCredentialResponse,
) error {
	result, err := h.svc.UpdateCredential(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateRotationConfig updates a credential rotation policy.
func (h *Handler) UpdateRotationConfig(
	ctx context.Context,
	req *pb.UpdateRotationConfigRequest,
	rsp *pb.UpdateRotationConfigResponse,
) error {
	result, err := h.svc.UpdateRotationConfig(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// VerifyCredential verifies a credential.
func (h *Handler) VerifyCredential(
	ctx context.Context,
	req *pb.VerifyCredentialRequest,
	rsp *pb.VerifyCredentialResponse,
) error {
	result, err := h.svc.VerifyCredential(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
