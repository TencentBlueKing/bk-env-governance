// Package extapi 按配置装配出网客户端。
package extapi

import (
	"fmt"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

// ClientSet 已装配的出网客户端。未配置的字段为 nil。
type ClientSet struct {
	BCS    bcs.Client
	BKCC   bkcc.HostClient
	BKSops bksops.Client
	TxCMDB txcmdb.ContainerClient
}

// NewClientSet 按配置构造出网客户端。url_tmpl 为空则不构造依赖 APIGW 的客户端；模板非法则返回错误。
func NewClientSet(cfg config.ExtAPIConfig, logger *zap.Logger) (*ClientSet, error) {
	cs := &ClientSet{}
	tx := txcmdb.NewClient(txcmdb.Config{
		BaseURL: cfg.TxCMDB.BaseURL, AppID: cfg.TxCMDB.AppID, AppKey: cfg.TxCMDB.AppKey}, logger)
	if tx != nil {
		cs.TxCMDB = tx
	}
	if cfg.BkAPIGW.URLTmpl == "" {
		return cs, nil
	}
	gw, err := gateway.NewFromConfig(cfg.BkAPIGW.WithGateway(cfg.BCS), bcs.APIName, logger)
	if err != nil {
		return nil, fmt.Errorf("extapi bcs: %w", err)
	}
	cs.BCS = bcs.NewClient(gw)
	ccGW, err := gateway.NewFromConfig(cfg.BkAPIGW.WithGateway(cfg.BKCC), bkcc.APIName, logger)
	if err != nil {
		return nil, err
	}
	cs.BKCC = bkcc.NewHostClient(ccGW)
	sopsCfg := cfg.BkAPIGW.WithGateway(cfg.BKSops)
	sopsGW, err := gateway.NewFromConfig(sopsCfg, bksops.APIName, logger)
	if err != nil {
		return nil, err
	}
	cs.BKSops = bksops.NewClient(&bksops.Config{
		APIURL: sopsGW.BaseURL(), AppCode: sopsCfg.AppCode, AppSecret: sopsCfg.AppSecret}, logger)
	return cs, nil
}
