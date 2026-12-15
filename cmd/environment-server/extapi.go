package main

import (
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkci"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/iam"
	"github.com/Tencent/bk-env-governance/pkg/extapi/tof"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

// newBkccClient 构造蓝鲸 CMDB 客户端。
func newBkccClient(logger log.Logger) (bkcc.Client, error) {
	gw, err := newBkAPIGWClient(bkcc.APIName, config.EnvSrv.ExtAPI.BKCC, logger)
	if err != nil {
		return nil, fmt.Errorf("bkcc client: %w", err)
	}
	return bkcc.NewClient(gw), nil
}

// newBCSClient 构造 BCS 项目客户端。TE 版本下新建项目走蓝盾，需额外注入
// 蓝盾、TOF、内部 CMDB 依赖；其余版本保持 CE 行为。
func newBCSClient(logger log.Logger, bkccClient bkcc.Client) (bcs.Client, error) {
	gw, err := newBkAPIGWClient(bcs.APIName, config.EnvSrv.ExtAPI.BCS, logger)
	if err != nil {
		return nil, fmt.Errorf("bcs project client: %w", err)
	}
	if !config.IsTE(config.EnvSrv.Edition) {
		return bcs.NewClient(gw), nil
	}
	bkciGW, err := newBkAPIGWClient(bkci.APIName, config.EnvSrv.ExtAPI.BKCI, logger)
	if err != nil {
		return nil, fmt.Errorf("bkci client: %w", err)
	}
	extAPI := config.EnvSrv.ExtAPI
	return bcs.NewClient(gw, bcs.WithTE(bcs.TEDeps{
		Bkci: bkciGW,
		TOF: tof.Config{
			Endpoint:  extAPI.TOF.Endpoint,
			AppCode:   extAPI.BkAPIGW.AppCode,
			AppSecret: extAPI.BkAPIGW.AppSecret,
		},
		TxCMDB: txcmdb.Config{
			BaseURL: extAPI.TxCMDB.BaseURL,
			AppID:   extAPI.TxCMDB.AppID,
			AppKey:  extAPI.TxCMDB.AppKey,
		},
		BKCC:   bkccClient,
		Logger: logger.Underlying(),
	})), nil
}

// newIAMClient 构造权限中心 management 客户端。system_id 与 bcs_system_id 均必填。
func newIAMClient(logger log.Logger) (iam.Client, error) {
	iamCfg := config.EnvSrv.ExtAPI.IAM
	if iamCfg.SystemID == "" {
		return nil, fmt.Errorf("iam client: system_id is required")
	}
	if iamCfg.BCSSystemID == "" {
		return nil, fmt.Errorf("iam client: bcs_system_id is required")
	}
	// 分级管理员与授权接口耗时高于其他网关调用，单独放宽超时。
	gw, err := newBkAPIGWClient(iam.APIName, config.ExtAPIGatewayStage{Stage: iamCfg.Stage}, logger,
		gateway.WithTimeout(60*time.Second))
	if err != nil {
		return nil, fmt.Errorf("iam client: %w", err)
	}
	return iam.NewClient(gw, iamCfg.SystemID), nil
}

// newBkAPIGWClient 按 apiName 渲染蓝鲸 APIGW 根地址并构造网关客户端，gw 覆盖 stage 与应用凭证。
// url_tmpl 为空或模板非法时返回 error。
func newBkAPIGWClient(
	apiName string, gw config.ExtAPIGatewayStage, logger log.Logger, opts ...gateway.Option,
) (*gateway.Client, error) {
	return gateway.NewFromConfig(config.EnvSrv.ExtAPI.BkAPIGW.WithGateway(gw), apiName, logger.Underlying(), opts...)
}
