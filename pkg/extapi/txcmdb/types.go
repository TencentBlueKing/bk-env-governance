package txcmdb

// Config Tx CMDB 客户端配置。签名头用 AppID/AppKey，不走蓝鲸 APIGW。
type Config struct {
	BaseURL string
	AppID   string
	AppKey  string
}

// Level2BusinessDetail 二级业务明细。
type Level2BusinessDetail struct {
	Level1BizID    string
	Level1BizName  string
	Level2BizID    string
	Level2BizName  string
	ObsProductID   string
	ObsProductName string
}
