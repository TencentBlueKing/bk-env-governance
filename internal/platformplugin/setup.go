// Package platformplugin implements the platform plugin for managing K8S resources.
package platformplugin

import (
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/cluster"
	etcdplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/etcd"
	listenerplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/listener"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/localcluster"
	mysqlplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/mysql"
	namespaceplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/namespace"
	targetgroupplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/targetgroup"
	"github.com/Tencent/bk-env-governance/pkg/extapi"
)

// RegisterPlugins 注册所有插件到全局 Registry
func RegisterPlugins(
	bcsClient bcs.Client,
	hcmClient hcm.Client,
	extAPI *extapi.ClientSet,
	logger *zap.Logger,
) {
	k8sClientFactory := NewK8SClientFactory(bcsClient, logger)
	plugin.Register(cluster.New(cluster.NewBCSClientAdapter(bcsClient), logger))
	plugin.Register(localcluster.New(logger))
	plugin.Register(namespaceplugin.New(k8sClientFactory, extAPI.BCS, logger))
	plugin.Register(etcdplugin.New(k8sClientFactory, logger))
	plugin.Register(mysqlplugin.New(k8sClientFactory, logger))
	if hcmClient != nil {
		plugin.Register(targetgroupplugin.New(hcmClient, logger))
		plugin.Register(listenerplugin.New(hcmClient, logger))
	}
}
