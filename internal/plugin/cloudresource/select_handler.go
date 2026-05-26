// Package cloudresource provides cloud resource select handlers.
package cloudresource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
)

// cleanParam trims trailing "?" from query param values.
// bkui-form's default request() always appends "?<params>" to GET URLs,
// so when the URL already contains query params, the last value gets a trailing "?".
func cleanParam(v string) string {
	return strings.TrimRight(v, "?")
}

// SelectOption is the standard {label, value} format expected by bkui-form datasource.
type SelectOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// SelectHandlers provides HTTP handlers that return []{label, value} arrays
// for bkui-form remote datasource, bypassing the gRPC-Gateway data wrapper.
type SelectHandlers struct {
	client      pb.PluginResourceServiceClient
	spaceClient spacepb.SpaceServiceClient
	logger      *zap.Logger
}

// NewSelectHandlers creates handlers backed by a gRPC PluginResourceService client.
func NewSelectHandlers(
	client pb.PluginResourceServiceClient,
	spaceClient spacepb.SpaceServiceClient,
	logger *zap.Logger,
) *SelectHandlers {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &SelectHandlers{client: client, spaceClient: spaceClient, logger: logger}
}

// RegisterRoutes registers all select endpoints on the given ServeMux.
func (h *SelectHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/plugin-resources/select/regions", h.Regions)
	mux.HandleFunc("/api/v1/plugin-resources/select/vpcs", h.Vpcs)
	mux.HandleFunc("/api/v1/plugin-resources/select/subnets", h.Subnets)
	mux.HandleFunc("/api/v1/plugin-resources/select/zones", h.Zones)
}

// Regions returns regions as [{label, value}].
// GET /api/v1/plugin-resources/select/regions
func (h *SelectHandlers) Regions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	resp, err := h.client.ListRegions(r.Context(), &pb.ListRegionsRequest{})
	if err != nil {
		h.logger.Error("failed to list regions for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list regions")
		return
	}

	options := make([]SelectOption, 0, len(resp.Regions))
	for _, region := range resp.Regions {
		options = append(options, SelectOption{
			Label: region.RegionName + " (" + region.RegionId + ")",
			Value: region.RegionId,
		})
	}
	writeJSON(w, options)
}

// Vpcs returns VPCs as [{label, value}].
// GET /api/v1/plugin-resources/select/vpcs?bk_biz_id=213&region=ap-shenzhen
// GET /api/v1/plugin-resources/select/vpcs?space_id=space-xxx&region=ap-shenzhen
func (h *SelectHandlers) Vpcs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bkBizID, err := h.resolveBkBizID(r.Context(), r.URL.Query())
	region := cleanParam(r.URL.Query().Get("region"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if region == "" {
		writeJSONError(w, http.StatusBadRequest, "region is required")
		return
	}

	resp, err := h.client.ListVpcs(r.Context(), &pb.ListVpcsRequest{
		BkBizId: bkBizID,
		Region:  region,
	})
	if err != nil {
		h.logger.Error("failed to list vpcs for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list vpcs")
		return
	}

	options := make([]SelectOption, 0, len(resp.Vpcs))
	for _, vpc := range resp.Vpcs {
		label := vpc.Name
		if label == "" {
			label = vpc.CloudId
		} else {
			label = vpc.Name + " (" + vpc.CloudId + ")"
		}
		options = append(options, SelectOption{
			Label: label,
			Value: vpc.CloudId,
		})
	}
	writeJSON(w, options)
}

// Subnets returns subnets as [{label, value}].
// GET /api/v1/plugin-resources/select/subnets?bk_biz_id=213&region=ap-shenzhen&cloud_vpc_id=vpc-xxx
// GET /api/v1/plugin-resources/select/subnets?space_id=space-xxx&region=ap-shenzhen&cloud_vpc_id=vpc-xxx
func (h *SelectHandlers) Subnets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	q := r.URL.Query()
	bkBizID, err := h.resolveBkBizID(r.Context(), q)
	region := cleanParam(q.Get("region"))
	cloudVpcID := cleanParam(q.Get("cloud_vpc_id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if region == "" || cloudVpcID == "" {
		writeJSONError(w, http.StatusBadRequest, "region and cloud_vpc_id are required")
		return
	}

	resp, err := h.client.ListSubnets(r.Context(), &pb.ListSubnetsRequest{
		BkBizId:    bkBizID,
		Region:     region,
		CloudVpcId: cloudVpcID,
		Zone:       cleanParam(q.Get("zone")),
	})
	if err != nil {
		h.logger.Error("failed to list subnets for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list subnets")
		return
	}

	options := make([]SelectOption, 0, len(resp.Subnets))
	for _, subnet := range resp.Subnets {
		label := subnet.Name
		if label == "" {
			label = subnet.CloudId
		} else {
			label = subnet.Name + " (" + subnet.CloudId + ")"
		}
		if subnet.Zone != "" {
			label += " [" + subnet.Zone + "]"
		}
		options = append(options, SelectOption{
			Label: label,
			Value: subnet.CloudId,
		})
	}
	writeJSON(w, options)
}

// Zones returns available zones as [{label, value}].
// GET /api/v1/plugin-resources/select/zones?region=ap-shenzhen
func (h *SelectHandlers) Zones(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	region := cleanParam(r.URL.Query().Get("region"))
	if region == "" {
		writeJSONError(w, http.StatusBadRequest, "region is required")
		return
	}

	resp, err := h.client.ListZones(r.Context(), &pb.ListZonesRequest{
		Region: region,
	})
	if err != nil {
		h.logger.Error("failed to list zones for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list zones")
		return
	}

	options := make([]SelectOption, 0, len(resp.Zones))
	for _, zone := range resp.Zones {
		options = append(options, SelectOption{
			Label: zone.NameCn,
			Value: zone.Name,
		})
	}
	writeJSON(w, options)
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (h *SelectHandlers) resolveBkBizID(ctx context.Context, query map[string][]string) (int64, error) {
	if bkBizID, _ := strconv.ParseInt(cleanParam(firstQueryValue(query, "bk_biz_id")), 10, 64); bkBizID > 0 {
		return bkBizID, nil
	}

	spaceID := cleanParam(firstQueryValue(query, "space_id"))
	if spaceID == "" {
		return 0, fmt.Errorf("bk_biz_id or space_id is required")
	}
	if h.spaceClient == nil {
		return 0, fmt.Errorf("space service client is not configured")
	}

	resp, err := h.spaceClient.GetSpace(ctx, &spacepb.GetSpaceRequest{SpaceId: spaceID})
	if err != nil {
		return 0, fmt.Errorf("failed to load space %s", spaceID)
	}
	if resp.Space == nil || resp.Space.BkBizId <= 0 {
		return 0, fmt.Errorf("space %s has no valid bk_biz_id", spaceID)
	}
	return int64(resp.Space.BkBizId), nil
}

func firstQueryValue(query map[string][]string, key string) string {
	values := query[key]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
