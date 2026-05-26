// Package cmdb provides package functionality.
package cmdb

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/component/cmdb"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockCMDB struct {
	groups      []cmdb.BusinessGroup
	departments []cmdb.BusinessDepartment
	products    []cmdb.OperationProduct
	level1      []cmdb.BusinessLevel1
	level2      []cmdb.BusinessLevel2
	businesses  *cmdb.SearchBusinessesResult
	err         error
}

func (m *mockCMDB) QueryBusinessGroups(_ context.Context) ([]cmdb.BusinessGroup, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.groups, nil
}

func (m *mockCMDB) QueryBusinessDepartments(
	_ context.Context,
	_ string,
	_ string,
	_ int,
) ([]cmdb.BusinessDepartment, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.departments, nil
}

func (m *mockCMDB) QueryOperationProducts(
	_ context.Context,
	_ *cmdb.OperationProductFilter,
) ([]cmdb.OperationProduct, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.products, nil
}

func (m *mockCMDB) QueryBusinessLevel1(
	_ context.Context,
	_ *cmdb.BusinessLevel1Filter,
	_ int,
) ([]cmdb.BusinessLevel1, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.level1, nil
}

func (m *mockCMDB) QueryBusinessLevel2(
	_ context.Context,
	_ *cmdb.BusinessLevel2Filter,
	_ int,
) ([]cmdb.BusinessLevel2, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.level2, nil
}

func (m *mockCMDB) SearchBusinesses(
	_ context.Context,
	params cmdb.SearchBusinessesParams,
) (*cmdb.SearchBusinessesResult, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.businesses == nil {
		return &cmdb.SearchBusinessesResult{}, nil
	}
	if params.BkBizID > 0 {
		filtered := make([]cmdb.CMDBBusinessInfo, 0, len(m.businesses.Businesses))
		for _, item := range m.businesses.Businesses {
			if item.BkBizID == params.BkBizID {
				filtered = append(filtered, item)
			}
		}
		return &cmdb.SearchBusinessesResult{Count: int64(len(filtered)), Businesses: filtered}, nil
	}
	return m.businesses, nil
}

func TestListBusinessGroups_NoCMDB(t *testing.T) {
	h := NewHandler(nil, nil, zap.NewNop())
	err := h.ListBusinessGroups(context.Background(), &pb.ListBusinessGroupsRequest{}, &pb.ListBusinessGroupsResponse{})
	st, _ := status.FromError(err)
	if st.Code() != codes.Unavailable {
		t.Fatalf("expected Unavailable, got %v", st.Code())
	}
}

func TestListBusinessGroups_Success(t *testing.T) {
	m := &mockCMDB{groups: []cmdb.BusinessGroup{{ID: "1", Name: "BG"}}}
	h := NewHandler(m, nil, zap.NewNop())
	rsp := &pb.ListBusinessGroupsResponse{}
	err := h.ListBusinessGroups(context.Background(), &pb.ListBusinessGroupsRequest{}, rsp)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.Total != 1 || rsp.Groups[0].Name != "BG" {
		t.Fatalf("unexpected: %+v", rsp)
	}
}

func TestSearchBusinessDepartments_NoCMDB(t *testing.T) {
	h := NewHandler(nil, nil, zap.NewNop())
	err := h.SearchBusinessDepartments(
		context.Background(),
		&pb.SearchBusinessDepartmentsRequest{},
		&pb.SearchBusinessDepartmentsResponse{},
	)
	st, _ := status.FromError(err)
	if st.Code() != codes.Unavailable {
		t.Fatalf("expected Unavailable, got %v", st.Code())
	}
}

func TestSearchBusinessDepartments_Success(t *testing.T) {
	m := &mockCMDB{departments: []cmdb.BusinessDepartment{{ID: "d1", Name: "研发部"}}}
	h := NewHandler(m, nil, zap.NewNop())
	rsp := &pb.SearchBusinessDepartmentsResponse{}
	err := h.SearchBusinessDepartments(
		context.Background(),
		&pb.SearchBusinessDepartmentsRequest{BusinessDepartmentName: "研发部"},
		rsp,
	)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.Total != 1 || rsp.Departments[0].Name != "研发部" {
		t.Fatalf("unexpected: %+v", rsp)
	}
}

func TestListCommonCountries(t *testing.T) {
	h := NewHandler(nil, nil, zap.NewNop())
	rsp := &pb.ListCommonCountriesResponse{}
	err := h.ListCommonCountries(context.Background(), &pb.ListCommonCountriesRequest{}, rsp)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.Total != 58 {
		t.Fatalf("expected 58 countries, got %d", rsp.Total)
	}
}

func TestListCommonProvinces_ChinaVsOther(t *testing.T) {
	h := NewHandler(nil, nil, zap.NewNop())
	rCN := &pb.ListCommonProvincesResponse{}
	if err := h.ListCommonProvinces(context.Background(), &pb.ListCommonProvincesRequest{CountryId: 1}, rCN); err != nil {
		t.Fatal(err)
	}
	if rCN.Total != 33 {
		t.Fatalf("china provinces: expected 33, got %d", rCN.Total)
	}
	rOther := &pb.ListCommonProvincesResponse{}
	if err := h.ListCommonProvinces(
		context.Background(),
		&pb.ListCommonProvincesRequest{CountryId: 2},
		rOther,
	); err != nil {
		t.Fatal(err)
	}
	if rOther.Total != 1 || rOther.Provinces[0].Name != "默认" {
		t.Fatalf("non-china: %+v", rOther)
	}
}

func TestListCommonISPs(t *testing.T) {
	h := NewHandler(nil, nil, zap.NewNop())
	rsp := &pb.ListCommonISPsResponse{}
	if err := h.ListCommonISPs(context.Background(), &pb.ListCommonISPsRequest{}, rsp); err != nil {
		t.Fatal(err)
	}
	if rsp.Total != 38 {
		t.Fatalf("expected 38 isps, got %d", rsp.Total)
	}
}

func TestSearchBusinesses_NoBKCMDB(t *testing.T) {
	h := NewHandler(nil, nil, zap.NewNop())
	err := h.SearchBusinesses(context.Background(), &pb.SearchBusinessesRequest{}, &pb.SearchBusinessesResponse{})
	st, _ := status.FromError(err)
	if st.Code() != codes.Unavailable {
		t.Fatalf("expected Unavailable, got %v", st.Code())
	}
}

func TestSearchBusinesses_Success(t *testing.T) {
	m := &mockCMDB{
		businesses: &cmdb.SearchBusinessesResult{
			Count: 1,
			Businesses: []cmdb.CMDBBusinessInfo{
				{BkBizID: 2, BkBizName: "蓝鲸游戏", BkSupplierAccount: "0"},
			},
		},
	}
	h := NewHandler(nil, m, zap.NewNop())
	rsp := &pb.SearchBusinessesResponse{}
	err := h.SearchBusinesses(
		context.Background(),
		&pb.SearchBusinessesRequest{Keyword: "蓝鲸", Start: 10, Limit: 20},
		rsp,
	)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.Count != 1 || rsp.Businesses[0].BkBizName != "蓝鲸游戏" {
		t.Fatalf("unexpected: %+v", rsp)
	}
}

func TestSearchBusinesses_FilterByBkBizID(t *testing.T) {
	m := &mockCMDB{
		businesses: &cmdb.SearchBusinessesResult{
			Count: 2,
			Businesses: []cmdb.CMDBBusinessInfo{
				{BkBizID: 1, BkBizName: "A"},
				{BkBizID: 2, BkBizName: "蓝鲸游戏", BkBizMaintainer: "alice"},
			},
		},
	}
	h := NewHandler(nil, m, zap.NewNop())
	rsp := &pb.SearchBusinessesResponse{}
	err := h.SearchBusinesses(context.Background(), &pb.SearchBusinessesRequest{BkBizId: 2}, rsp)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.Count != 1 ||
		len(rsp.Businesses) != 1 ||
		rsp.Businesses[0].BkBizName != "蓝鲸游戏" ||
		rsp.Businesses[0].BkBizMaintainer != "alice" {
		t.Fatalf("unexpected: %+v", rsp)
	}
}
