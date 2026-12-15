package bkcc

// SearchBusinessesParams 蓝鲸 CMDB 业务搜索参数。分页不对外暴露。
type SearchBusinessesParams struct {
	Keyword string
	BkBizID int64
}

// SearchBusinessesResult 业务搜索结果。
type SearchBusinessesResult struct {
	Count      int64
	Businesses []Business
}

// Business 蓝鲸 CMDB 业务信息。
type Business struct {
	BkBizID         int64  `json:"bk_biz_id"`
	BkBizName       string `json:"bk_biz_name"`
	BkBizMaintainer string `json:"bk_biz_maintainer"`
	BkBizProductor  string `json:"bk_biz_productor"`
	BkBizDeveloper  string `json:"bk_biz_developer"`
	BkBizTester     string `json:"bk_biz_tester"`
	// Level2BizID 二级业务 ID（腾讯 CC 字段 bs2_name_id），供内部版查运营产品。
	Level2BizID string `json:"bs2_name_id"`
}
