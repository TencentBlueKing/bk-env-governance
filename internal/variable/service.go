// Package variable provides variable management service.
package variable

import (
	"context"
	"fmt"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/variable"
)

const (
	importConflictStrategySkip = "skip"
	importResultActionFailed   = "failed"
)

// Service provides variable business logic.
type Service struct {
	store        variable.VariableStore
	historyStore variable.VariableHistoryStore
	encryption   crypto.EncryptionService
	resolver     *Resolver
	renderer     *Renderer
	importer     *Importer
}

// NewService creates a new variable service.
func NewService(
	store variable.VariableStore,
	historyStore variable.VariableHistoryStore,
	encryption crypto.EncryptionService,
) *Service {
	return &Service{
		store:        store,
		historyStore: historyStore,
		encryption:   encryption,
		resolver:     NewResolver(store, encryption),
		renderer:     NewRenderer(),
		importer:     NewImporter(),
	}
}

// CreateVariable creates a new variable.
func (s *Service) CreateVariable(
	ctx context.Context,
	req *pb.CreateVariableRequest,
) (*pb.CreateVariableResponse, error) {
	// Validate request
	if err := ValidateCreateRequest(req); err != nil {
		return nil, err
	}

	// Parse space ID
	spaceID := req.SpaceId

	// Check if key already exists in scope
	exists, err := s.store.Exists(ctx, spaceID, req.Scope, req.ScopeId, req.Key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if exists {
		return nil, ErrVariableKeyExists
	}

	// Create variable model
	v := &model.Variable{
		SpaceID:      spaceID,
		Scope:        req.Scope,
		ScopeID:      req.ScopeId,
		Key:          req.Key,
		Value:        req.Value,
		Type:         req.Type,
		Description:  req.Description,
		DefaultValue: req.DefaultValue,
		Validation:   ConvertValidationFromProto(req.Validation),
		Labels:       req.Labels,
		Version:      1,
	}
	v.CreatedBy = auth.GetOperator(ctx)
	v.UpdatedBy = auth.GetOperator(ctx)

	// Encrypt secret values
	if req.Type == model.VariableTypeSecret {
		encryptedValue, keyID, err := s.encryption.Encrypt(req.Value)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
		}
		v.Value = encryptedValue
		v.IsEncrypted = true
		v.EncryptionKeyID = keyID
	}

	// Create variable
	if err := s.store.Create(ctx, v); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Create history record
	s.createHistoryRecord(ctx, v, "create", "")

	return &pb.CreateVariableResponse{
		Variable: ConvertModelToProto(v, true),
	}, nil
}

// GetVariable retrieves a variable by ID or key.
func (s *Service) GetVariable(ctx context.Context, req *pb.GetVariableRequest) (*pb.GetVariableResponse, error) {
	var v *model.Variable
	var err error

	if req.VariableId != "" {
		// Get by ID
		id, parseErr := ParseID(req.VariableId)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
		}
		v, err = s.store.Get(ctx, id)
	} else if req.SpaceId != "" && req.Key != "" {
		// Get by key
		spaceID := req.SpaceId
		v, err = s.store.GetByKey(ctx, spaceID, req.Scope, req.ScopeId, req.Key)
	} else {
		return nil, fmt.Errorf("%w: must provide variable_id or (space_id, key)", ErrValidationFailed)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if v == nil {
		return nil, ErrVariableNotFound
	}

	return &pb.GetVariableResponse{
		Variable: ConvertModelToProto(v, true),
	}, nil
}

// UpdateVariable updates an existing variable.
func (s *Service) UpdateVariable(
	ctx context.Context,
	req *pb.UpdateVariableRequest,
) (*pb.UpdateVariableResponse, error) {
	// Validate request
	if err := ValidateUpdateRequest(req); err != nil {
		return nil, err
	}

	// Parse space ID
	spaceID := req.SpaceId

	// Get existing variable
	id, err := ParseID(req.VariableId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
	}

	v, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if v == nil {
		return nil, ErrVariableNotFound
	}

	// 验证变量是否属于请求的空间，防止跨空间数据泄露
	if v.SpaceID != spaceID {
		return nil, ErrVariableNotFound
	}

	// Update fields
	if req.Value != "" {
		if v.Type == model.VariableTypeSecret || v.IsEncrypted {
			encryptedValue, keyID, err := s.encryption.Encrypt(req.Value)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
			}
			v.Value = encryptedValue
			v.EncryptionKeyID = keyID
		} else {
			v.Value = req.Value
		}
	}
	if req.Description != "" {
		v.Description = req.Description
	}
	if req.DefaultValue != "" {
		v.DefaultValue = req.DefaultValue
	}
	if req.Validation != nil {
		v.Validation = ConvertValidationFromProto(req.Validation)
	}
	if req.Labels != nil {
		v.Labels = req.Labels
	}

	// Update metadata
	v.Version++
	v.UpdatedBy = auth.GetOperator(ctx)

	// Save changes
	if err := s.store.Update(ctx, v); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Create history record
	s.createHistoryRecord(ctx, v, "update", req.ChangeReason)

	return &pb.UpdateVariableResponse{
		Variable: ConvertModelToProto(v, true),
	}, nil
}

// DeleteVariable deletes a variable.
func (s *Service) DeleteVariable(ctx context.Context, req *pb.DeleteVariableRequest) error {
	if req.SpaceId == "" || req.VariableId == "" {
		return fmt.Errorf("%w: space_id and variable_id are required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	id, err := ParseID(req.VariableId)
	if err != nil {
		return fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
	}

	// Get existing variable for history
	v, err := s.store.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if v == nil {
		return ErrVariableNotFound
	}

	// 验证变量是否属于请求的空间，防止跨空间数据泄露
	if v.SpaceID != spaceID {
		return ErrVariableNotFound
	}

	// Create delete history record before deletion
	s.createHistoryRecord(ctx, v, "delete", req.ChangeReason)

	// Delete variable
	if err := s.store.Delete(ctx, id); err != nil {
		return fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return nil
}

// ListVariables lists variables with pagination and filtering.
func (s *Service) ListVariables(ctx context.Context, req *pb.ListVariablesRequest) (*pb.ListVariablesResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	opts := &variable.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// Add filters
	if req.Type != "" {
		opts.Filters["type"] = req.Type
	}
	if req.Keyword != "" {
		opts.Filters["keyword"] = req.Keyword
	}

	var variables []*model.Variable
	var total int64
	var err error

	if req.Scope != "" {
		variables, total, err = s.store.ListByScope(ctx, spaceID, req.Scope, req.ScopeId, opts)
	} else {
		variables, total, err = s.store.ListBySpace(ctx, spaceID, opts)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Convert to proto
	pbVariables := make([]*pb.Variable, len(variables))
	for i, v := range variables {
		pbVariables[i] = ConvertModelToProto(v, true)
	}

	return &pb.ListVariablesResponse{
		Variables: pbVariables,
		Total:     int32(total),
		Page:      int32(opts.Page),
		PageSize:  int32(opts.PageSize),
	}, nil
}

// BatchCreateVariables creates multiple variables.
func (s *Service) BatchCreateVariables(
	ctx context.Context,
	req *pb.BatchCreateVariablesRequest,
) (*pb.BatchCreateVariablesResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	results := make([]*pb.BatchVariableResult, 0, len(req.Variables))
	successCount := 0
	failedCount := 0

	for _, item := range req.Variables {
		result := &pb.BatchVariableResult{
			Key: item.Key,
		}

		// Validate key
		if err := ValidateKey(item.Key); err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(err)
			result.ErrorMessage = err.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		// Check if exists
		exists, err := s.store.Exists(ctx, spaceID, req.Scope, req.ScopeId, item.Key)
		if err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrInternalError)
			result.ErrorMessage = err.Error()
			failedCount++
			results = append(results, result)
			continue
		}
		if exists {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrVariableKeyExists)
			result.ErrorMessage = ErrVariableKeyExists.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		// Create variable
		v := &model.Variable{
			SpaceID:     spaceID,
			Scope:       req.Scope,
			ScopeID:     req.ScopeId,
			Key:         item.Key,
			Value:       item.Value,
			Type:        item.Type,
			Description: item.Description,
			Version:     1,
		}
		v.CreatedBy = auth.GetOperator(ctx)
		v.UpdatedBy = auth.GetOperator(ctx)

		// Encrypt secret values
		if item.Type == model.VariableTypeSecret {
			encryptedValue, keyID, err := s.encryption.Encrypt(item.Value)
			if err != nil {
				result.Success = false
				result.ErrorCode = ErrorCode(ErrEncryptionFailed)
				result.ErrorMessage = ErrEncryptionFailed.Error()
				failedCount++
				results = append(results, result)
				continue
			}
			v.Value = encryptedValue
			v.IsEncrypted = true
			v.EncryptionKeyID = keyID
		}

		if err := s.store.Create(ctx, v); err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrInternalError)
			result.ErrorMessage = err.Error()
			failedCount++
		} else {
			result.Success = true
			result.Variable = ConvertModelToProto(v, true)
			successCount++
			s.createHistoryRecord(ctx, v, "create", "batch create")
		}

		results = append(results, result)
	}

	return &pb.BatchCreateVariablesResponse{
		SuccessCount: int32(successCount),
		FailedCount:  int32(failedCount),
		Results:      results,
	}, nil
}

// BatchUpdateVariables updates multiple variables.
func (s *Service) BatchUpdateVariables(
	ctx context.Context,
	req *pb.BatchUpdateVariablesRequest,
) (*pb.BatchUpdateVariablesResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	results := make([]*pb.BatchVariableResult, 0, len(req.Variables))
	successCount := 0
	failedCount := 0

	for _, item := range req.Variables {
		result := &pb.BatchVariableResult{}

		id, err := ParseID(item.VariableId)
		if err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrValidationFailed)
			result.ErrorMessage = "invalid variable_id"
			failedCount++
			results = append(results, result)
			continue
		}

		v, err := s.store.Get(ctx, id)
		if err != nil || v == nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrVariableNotFound)
			result.ErrorMessage = ErrVariableNotFound.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		// 验证变量是否属于请求的空间，防止跨空间数据泄露
		if v.SpaceID != spaceID {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrVariableNotFound)
			result.ErrorMessage = ErrVariableNotFound.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		result.Key = v.Key

		// Update value
		if v.IsEncrypted || v.Type == model.VariableTypeSecret {
			encryptedValue, keyID, err := s.encryption.Encrypt(item.Value)
			if err != nil {
				result.Success = false
				result.ErrorCode = ErrorCode(ErrEncryptionFailed)
				result.ErrorMessage = err.Error()
				failedCount++
				results = append(results, result)
				continue
			}
			v.Value = encryptedValue
			v.EncryptionKeyID = keyID
		} else {
			v.Value = item.Value
		}

		v.Version++
		v.UpdatedBy = auth.GetOperator(ctx)

		if err := s.store.Update(ctx, v); err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrInternalError)
			result.ErrorMessage = err.Error()
			failedCount++
		} else {
			result.Success = true
			result.Variable = ConvertModelToProto(v, true)
			successCount++
			s.createHistoryRecord(ctx, v, "update", req.ChangeReason)
		}

		results = append(results, result)
	}

	return &pb.BatchUpdateVariablesResponse{
		SuccessCount: int32(successCount),
		FailedCount:  int32(failedCount),
		Results:      results,
	}, nil
}

// BatchDeleteVariables deletes multiple variables.
func (s *Service) BatchDeleteVariables(
	ctx context.Context,
	req *pb.BatchDeleteVariablesRequest,
) (*pb.BatchDeleteVariablesResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	results := make([]*pb.BatchDeleteResult, 0, len(req.VariableIds))
	successCount := 0
	failedCount := 0

	for _, varID := range req.VariableIds {
		result := &pb.BatchDeleteResult{
			VariableId: varID,
		}

		id, err := ParseID(varID)
		if err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrValidationFailed)
			result.ErrorMessage = "invalid variable_id"
			failedCount++
			results = append(results, result)
			continue
		}

		v, err := s.store.Get(ctx, id)
		if err != nil || v == nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrVariableNotFound)
			result.ErrorMessage = ErrVariableNotFound.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		// 验证变量是否属于请求的空间，防止跨空间数据泄露
		if v.SpaceID != spaceID {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrVariableNotFound)
			result.ErrorMessage = ErrVariableNotFound.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		s.createHistoryRecord(ctx, v, "delete", req.ChangeReason)

		if err := s.store.Delete(ctx, id); err != nil {
			result.Success = false
			result.ErrorCode = ErrorCode(ErrInternalError)
			result.ErrorMessage = err.Error()
			failedCount++
		} else {
			result.Success = true
			successCount++
		}

		results = append(results, result)
	}

	return &pb.BatchDeleteVariablesResponse{
		SuccessCount: int32(successCount),
		FailedCount:  int32(failedCount),
		Results:      results,
	}, nil
}

// ResolveVariables resolves variables with inheritance.
func (s *Service) ResolveVariables(
	ctx context.Context,
	req *pb.ResolveVariablesRequest,
) (*pb.ResolveVariablesResponse, error) {
	if err := ValidateResolveRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	resolved, err := s.resolver.ResolveVariables(
		ctx,
		spaceID,
		req.EnvironmentId,
		req.ComponentId,
		req.Keys,
		req.IncludeSecrets,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Convert to proto
	pbVariables := make([]*pb.ResolvedVariable, 0, len(resolved))
	for _, v := range resolved {
		pbVariables = append(pbVariables, &pb.ResolvedVariable{
			Key:           v.Key,
			Value:         v.Value,
			Type:          v.Type,
			SourceScope:   v.SourceScope,
			SourceScopeId: v.SourceScopeID,
			IsOverridden:  v.IsOverridden,
			IsEncrypted:   v.IsEncrypted,
		})
	}

	return &pb.ResolveVariablesResponse{
		Variables: pbVariables,
	}, nil
}

// RenderTemplate renders a template with variables.
func (s *Service) RenderTemplate(
	ctx context.Context,
	req *pb.RenderTemplateRequest,
) (*pb.RenderTemplateResponse, error) {
	if err := ValidateRenderRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	// Resolve variables
	vars, err := s.resolver.ResolveToMap(ctx, spaceID, req.EnvironmentId, req.ComponentId, true)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Get encrypted keys for masking
	resolved, err := s.resolver.ResolveVariables(ctx, spaceID, req.EnvironmentId, req.ComponentId, nil, true)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	encryptedKeys := make(map[string]bool)
	for _, v := range resolved {
		encryptedKeys[v.Key] = v.IsEncrypted
	}

	// Render template
	result, err := s.renderer.Render(req.Template, vars, req.ExtraVars, encryptedKeys)
	if err != nil {
		return nil, err
	}

	return &pb.RenderTemplateResponse{
		Rendered:    result.Rendered,
		MissingVars: result.MissingVars,
		UsedVars:    result.UsedVars,
	}, nil
}

// ValidateVariable validates a variable value.
func (s *Service) ValidateVariable(
	ctx context.Context,
	req *pb.ValidateVariableRequest,
) (*pb.ValidateVariableResponse, error) {
	// If VariableId is not provided and no validation rules provided, we need at least a value or validation
	if req.VariableId == "" && req.Validation == nil {
		return nil, fmt.Errorf("%w: must provide variable_id or validation rules", ErrValidationFailed)
	}

	var validation *pb.VariableValidation

	if req.VariableId != "" {
		// 当通过 variable_id 获取校验规则时，需要验证空间归属
		if req.SpaceId == "" {
			return nil, fmt.Errorf("%w: space_id is required when using variable_id", ErrValidationFailed)
		}

		spaceID := req.SpaceId

		id, err := ParseID(req.VariableId)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
		}

		v, err := s.store.Get(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
		}
		if v == nil {
			return nil, ErrVariableNotFound
		}

		// 验证变量是否属于请求的空间，防止跨空间数据泄露
		if v.SpaceID != spaceID {
			return nil, ErrVariableNotFound
		}

		validation = ConvertValidationToProto(&v.Validation)
	} else {
		validation = req.Validation
	}

	errors := ValidateVariableValue(req.Value, validation)

	return &pb.ValidateVariableResponse{
		Valid:  len(errors) == 0,
		Errors: errors,
	}, nil
}

// ExportVariables exports variables.
func (s *Service) ExportVariables(
	ctx context.Context,
	req *pb.ExportVariablesRequest,
) (*pb.ExportVariablesResponse, error) {
	if err := ValidateExportRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	var variables []*model.Variable
	var err error

	if req.Scope != "" {
		variables, _, err = s.store.ListByScope(ctx, spaceID, req.Scope, req.ScopeId, nil)
	} else {
		variables, _, err = s.store.ListBySpace(ctx, spaceID, nil)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	format := FormatJSON
	if req.Format != "" {
		format = ImportFormat(req.Format)
	}

	content, err := s.importer.Export(variables, format, req.IncludeSecrets)
	if err != nil {
		return nil, err
	}

	return &pb.ExportVariablesResponse{
		Content:       content,
		Format:        string(format),
		VariableCount: int32(len(variables)),
	}, nil
}

// ImportVariables imports variables.
func (s *Service) ImportVariables(
	ctx context.Context,
	req *pb.ImportVariablesRequest,
) (*pb.ImportVariablesResponse, error) {
	if err := ValidateImportRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	var format ImportFormat
	if req.Format != "" {
		format = ImportFormat(req.Format)
	} else {
		format = DetermineFormat(req.Content)
	}

	variables, err := s.importer.ParseImport(req.Content, format)
	if err != nil {
		return nil, err
	}

	conflictStrategy := req.ConflictStrategy
	if conflictStrategy == "" {
		conflictStrategy = importConflictStrategySkip
	}

	results := make([]*pb.ImportVariableResult, 0, len(variables))
	createdCount := 0
	updatedCount := 0
	skippedCount := 0
	failedCount := 0

	for _, importVar := range variables {
		result := &pb.ImportVariableResult{
			Key: importVar.Key,
		}

		// Validate key
		if err := ValidateKey(importVar.Key); err != nil {
			result.Action = importResultActionFailed
			result.ErrorMessage = err.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		// Check if exists
		existing, err := s.store.GetByKey(ctx, spaceID, req.Scope, req.ScopeId, importVar.Key)
		if err != nil {
			result.Action = importResultActionFailed
			result.ErrorMessage = err.Error()
			failedCount++
			results = append(results, result)
			continue
		}

		if existing != nil {
			// Variable exists - handle conflict
			switch conflictStrategy {
			case importConflictStrategySkip:
				result.Action = "skipped"
				skippedCount++
			case "error":
				result.Action = importResultActionFailed
				result.ErrorMessage = ErrVariableKeyExists.Error()
				failedCount++
			case "overwrite":
				// Update existing
				if importVar.Type == model.VariableTypeSecret || existing.IsEncrypted {
					encryptedValue, keyID, encErr := s.encryption.Encrypt(importVar.Value)
					if encErr != nil {
						result.Action = importResultActionFailed
						result.ErrorMessage = fmt.Errorf("%w: %v", ErrEncryptionFailed, encErr).Error()
						failedCount++
						break
					}
					existing.Value = encryptedValue
					existing.EncryptionKeyID = keyID
				} else {
					existing.Value = importVar.Value
				}
				existing.Description = importVar.Description
				existing.Version++
				existing.UpdatedBy = auth.GetOperator(ctx)

				if err := s.store.Update(ctx, existing); err != nil {
					result.Action = importResultActionFailed
					result.ErrorMessage = err.Error()
					failedCount++
				} else {
					result.Action = "updated"
					updatedCount++
					s.createHistoryRecord(ctx, existing, "update", "import")
				}
			}
		} else {
			// Create new variable
			v := &model.Variable{
				SpaceID:     spaceID,
				Scope:       req.Scope,
				ScopeID:     req.ScopeId,
				Key:         importVar.Key,
				Value:       importVar.Value,
				Type:        importVar.Type,
				Description: importVar.Description,
				Version:     1,
			}
			v.CreatedBy = auth.GetOperator(ctx)
			v.UpdatedBy = auth.GetOperator(ctx)

			if importVar.Type == "" {
				v.Type = model.VariableTypePlain
			}

			if importVar.Type == model.VariableTypeSecret {
				encryptedValue, keyID, encErr := s.encryption.Encrypt(importVar.Value)
				if encErr != nil {
					result.Action = importResultActionFailed
					result.ErrorMessage = fmt.Errorf("%w: %v", ErrEncryptionFailed, encErr).Error()
					failedCount++
					results = append(results, result)
					continue
				}
				v.Value = encryptedValue
				v.IsEncrypted = true
				v.EncryptionKeyID = keyID
			}

			if err := s.store.Create(ctx, v); err != nil {
				result.Action = importResultActionFailed
				result.ErrorMessage = err.Error()
				failedCount++
			} else {
				result.Action = "created"
				createdCount++
				s.createHistoryRecord(ctx, v, "create", "import")
			}
		}

		results = append(results, result)
	}

	return &pb.ImportVariablesResponse{
		CreatedCount: int32(createdCount),
		UpdatedCount: int32(updatedCount),
		SkippedCount: int32(skippedCount),
		FailedCount:  int32(failedCount),
		Results:      results,
	}, nil
}

// GetVariableHistory gets variable history.
func (s *Service) GetVariableHistory(
	ctx context.Context,
	req *pb.GetVariableHistoryRequest,
) (*pb.GetVariableHistoryResponse, error) {
	if err := ValidateGetHistoryRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	varID, err := ParseID(req.VariableId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
	}

	// 先获取变量以验证空间归属
	v, err := s.store.Get(ctx, varID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if v == nil {
		return nil, ErrVariableNotFound
	}

	// 验证变量是否属于请求的空间，防止跨空间数据泄露
	if v.SpaceID != spaceID {
		return nil, ErrVariableNotFound
	}

	opts := &variable.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	histories, total, err := s.historyStore.ListByVariable(ctx, varID, opts)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	pbRecords := make([]*pb.VariableHistoryRecord, len(histories))
	for i, h := range histories {
		pbRecords[i] = ConvertHistoryToProto(h, true)
	}

	return &pb.GetVariableHistoryResponse{
		Records:  pbRecords,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// RollbackVariable rolls back a variable to a previous version.
func (s *Service) RollbackVariable(
	ctx context.Context,
	req *pb.RollbackVariableRequest,
) (*pb.RollbackVariableResponse, error) {
	if err := ValidateRollbackRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	varID, err := ParseID(req.VariableId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
	}

	// Get current variable
	v, err := s.store.Get(ctx, varID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if v == nil {
		return nil, ErrVariableNotFound
	}

	// 验证变量是否属于请求的空间，防止跨空间数据泄露
	if v.SpaceID != spaceID {
		return nil, ErrVariableNotFound
	}

	// Get target version from history
	history, err := s.historyStore.GetVersion(ctx, varID, int(req.TargetVersion))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if history == nil {
		return nil, ErrVariableVersionNotFound
	}

	// Rollback to target version
	v.Value = history.Value
	v.Type = history.Type
	v.Key = history.Key
	v.IsEncrypted = history.IsEncrypted
	v.Version++
	v.UpdatedBy = auth.GetOperator(ctx)

	if err := s.store.Update(ctx, v); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	reason := req.ChangeReason
	if reason == "" {
		reason = fmt.Sprintf("rollback to version %d", req.TargetVersion)
	}
	s.createHistoryRecord(ctx, v, "update", reason)

	return &pb.RollbackVariableResponse{
		Variable: ConvertModelToProto(v, true),
	}, nil
}

// GetSecretValue gets the decrypted value of a secret variable.
func (s *Service) GetSecretValue(
	ctx context.Context,
	req *pb.GetSecretValueRequest,
) (*pb.GetSecretValueResponse, error) {
	if err := ValidateGetSecretRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	varID, err := ParseID(req.VariableId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid variable_id", ErrValidationFailed)
	}

	v, err := s.store.Get(ctx, varID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if v == nil {
		return nil, ErrVariableNotFound
	}

	// 验证变量是否属于请求的空间，防止跨空间数据泄露
	if v.SpaceID != spaceID {
		return nil, ErrVariableNotFound
	}

	if !v.IsEncrypted && v.Type != model.VariableTypeSecret {
		return nil, ErrUnsupportedOperation
	}

	// Decrypt the value
	decrypted, err := s.encryption.Decrypt(v.Value, v.EncryptionKeyID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	return &pb.GetSecretValueResponse{
		Value: decrypted,
	}, nil
}

// RotateEncryptionKey rotates the encryption key for all variables in a space.
func (s *Service) RotateEncryptionKey(
	ctx context.Context,
	req *pb.RotateEncryptionKeyRequest,
) (*pb.RotateEncryptionKeyResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	// Generate new key
	newKeyID, err := s.encryption.RotateKey()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	// Get all encrypted variables in space
	variables, _, err := s.store.ListBySpace(ctx, spaceID, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	rotatedCount := 0
	for _, v := range variables {
		if !v.IsEncrypted {
			continue
		}

		// Decrypt with old key
		decrypted, err := s.encryption.Decrypt(v.Value, v.EncryptionKeyID)
		if err != nil {
			continue // Skip variables that can't be decrypted
		}

		// Re-encrypt with new key
		encrypted, _, err := s.encryption.Encrypt(decrypted)
		if err != nil {
			continue
		}

		v.Value = encrypted
		v.EncryptionKeyID = newKeyID

		if err := s.store.Update(ctx, v); err == nil {
			rotatedCount++
		}
	}

	return &pb.RotateEncryptionKeyResponse{
		NewKeyId:     newKeyID,
		RotatedCount: int32(rotatedCount),
	}, nil
}

// createHistoryRecord creates a history record for a variable.
func (s *Service) createHistoryRecord(ctx context.Context, v *model.Variable, changeType, changeReason string) {
	if s.historyStore == nil {
		return
	}

	history := &model.VariableHistory{
		VariableID:   v.ID,
		SpaceID:      v.SpaceID,
		Version:      v.Version,
		Key:          v.Key,
		Value:        v.Value,
		Type:         v.Type,
		IsEncrypted:  v.IsEncrypted,
		ChangeType:   changeType,
		ChangedBy:    auth.GetOperator(ctx),
		ChangedAt:    time.Now(),
		ChangeReason: changeReason,
	}

	_ = s.historyStore.Create(ctx, history)
}
