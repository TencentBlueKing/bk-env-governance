// Package platformplugin implements the platform plugin for managing K8S resources.
package platformplugin

import (
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/cluster"
	etcdplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/etcd"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/localcluster"
	mysqlplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/mysql"
	namespaceplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/namespace"
)

// RegisterPlugins 注册所有插件到全局 Registry
// 在 platform-plugin 服务启动时调用，注册后 Handler 和 Registrar 可自动发现
func RegisterPlugins(bcsClient bcs.Client, logger *zap.Logger) {
	k8sClientFactory := NewK8SClientFactory(bcsClient, logger)
	plugin.Register(cluster.New(cluster.NewBCSClientAdapter(bcsClient), logger))
	plugin.Register(localcluster.New(logger))
	plugin.Register(namespaceplugin.New(k8sClientFactory, logger))
	plugin.Register(etcdplugin.New(k8sClientFactory, logger))
	plugin.Register(mysqlplugin.New(k8sClientFactory, logger))
}
