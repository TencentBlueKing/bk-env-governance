package hcm

import "fmt"

// COS HCM 路径判定（R-001）集中在本文件；Create/List/Delete 共用。
//
// 创建成功后 account_id 锁定：复用平台 create_committed 机制——已提交创建后
// UpdateInstance/SaveCanvas 拒绝修改 InputConfig（含 account_id），错误含「不支持编辑配置」；
// 不在 COS/HCM 层新增专用锁定逻辑（F-005 / AC-009）。草稿阶段仍可修改 account_id。

// useCOSNoBizPath 判定 COS 请求是否走无业务路径（R-001）。
// 显式非空且不等于配置默认账号 → 无业务；否则 → 业务。
// 须在空 account_id 回填默认账号之前调用。
func (c *hcmClient) useCOSNoBizPath(accountID string) bool {
	return accountID != "" && accountID != c.config.AccountID
}

// resolveCOSBucketURL 按 R-001 解析 Create/List/Delete 的 HCM URL。
// accountID 为判定前的原始值（可为空）。
func (c *hcmClient) resolveCOSBucketURL(bkBizID int64, operation, accountID string) string {
	if c.useCOSNoBizPath(accountID) {
		return fmt.Sprintf("%s/api/v1/cloud/cos/buckets/%s", c.config.APIURL, operation)
	}
	return fmt.Sprintf("%s/api/v1/cloud/bizs/%d/cos/buckets/%s", c.config.APIURL, bkBizID, operation)
}
