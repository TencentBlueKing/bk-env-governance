// Package types provides package functionality.
package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestComponentTypeConstants(t *testing.T) {
	assert.Equal(t, ComponentType("cluster"), ComponentTypeCluster)
	assert.Equal(t, ComponentType("namespace"), ComponentTypeNamespace)
	assert.Equal(t, ComponentType("etcd"), ComponentTypeEtcd)
	assert.Equal(t, ComponentType("mysql"), ComponentTypeMySQL)
	assert.Equal(t, ComponentType("helm_release"), ComponentTypeHelmRelease)
	assert.Equal(t, ComponentType("udns"), ComponentTypeUDNS)
	assert.Equal(t, ComponentType("clb"), ComponentTypeCLB)
	assert.Equal(t, ComponentType("target_group"), ComponentTypeTargetGroup)
	assert.Equal(t, ComponentType("listener"), ComponentTypeListener)
	assert.Equal(t, ComponentType("tcaplus"), ComponentTypeTcaplus)
	assert.Equal(t, ComponentType("rainbow_app"), ComponentTypeRainbowApp)
}

func TestSupportedComponents(t *testing.T) {
	assert.Contains(t, SupportedComponents, ComponentTypeCluster)
	assert.Contains(t, SupportedComponents, ComponentTypeNamespace)
	assert.NotContains(t, SupportedComponents, ComponentType("deployment"))
	assert.Contains(t, SupportedComponents, ComponentTypeEtcd)
	assert.Contains(t, SupportedComponents, ComponentTypeMySQL)
	assert.Contains(t, SupportedComponents, ComponentTypeHelmRelease)
	assert.Contains(t, SupportedComponents, ComponentTypeUDNS)
	assert.Contains(t, SupportedComponents, ComponentTypeCLB)
	assert.Contains(t, SupportedComponents, ComponentTypeCOS)
	assert.Contains(t, SupportedComponents, ComponentTypeGSLB)
	assert.Contains(t, SupportedComponents, ComponentTypeRedis)
	assert.Contains(t, SupportedComponents, ComponentTypeKafka)
	assert.Contains(t, SupportedComponents, ComponentTypeES)
	assert.Contains(t, SupportedComponents, ComponentTypeTargetGroup)
	assert.Contains(t, SupportedComponents, ComponentTypeListener)
	assert.Contains(t, SupportedComponents, ComponentTypeTcaplus)
	assert.Contains(t, SupportedComponents, ComponentTypeRainbowApp)
	assert.Contains(t, SupportedComponents, ComponentTypeRainbowEnv)
	assert.Contains(t, SupportedComponents, ComponentTypeMySQLAccount)
	assert.Contains(t, SupportedComponents, ComponentTypeSandbox)
	assert.Contains(t, SupportedComponents, ComponentTypeBinaryApp)
	assert.Len(t, SupportedComponents, 21)
}

func TestActionTypeConstants(t *testing.T) {
	assert.Equal(t, ActionType("create"), ActionCreate)
	assert.Equal(t, ActionType("update"), ActionUpdate)
	assert.Equal(t, ActionType("delete"), ActionDelete)
	assert.Equal(t, ActionType("get"), ActionGet)
	assert.Equal(t, ActionType("health_check"), ActionHealthCheck)
}

func TestStandardActions(t *testing.T) {
	assert.Len(t, StandardActions, 5)
	assert.Contains(t, StandardActions, ActionCreate)
	assert.Contains(t, StandardActions, ActionUpdate)
	assert.Contains(t, StandardActions, ActionDelete)
	assert.Contains(t, StandardActions, ActionGet)
	assert.Contains(t, StandardActions, ActionHealthCheck)
}

func TestNamespaceConfig(t *testing.T) {
	config := &NamespaceConfig{
		ClusterID: "BCS-K8S-00001",
		Name:      "test-namespace",
		Labels: map[string]string{
			"env": "test",
		},
		Annotations: map[string]string{
			"description": "test namespace",
		},
	}

	assert.Equal(t, "BCS-K8S-00001", config.ClusterID)
	assert.Equal(t, "test-namespace", config.Name)
	assert.Equal(t, "test", config.Labels["env"])
	assert.Equal(t, "test namespace", config.Annotations["description"])
}

func TestMySQLConfig(t *testing.T) {
	config := &MySQLConfig{
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "test-mysql",
		Username:    "root",
		Password:    "secret",
		Database:    "mydb",
		Image:       "mysql:8.0",
		StorageSize: "10Gi",
		Resources: &ResourceConfig{
			Requests: ResourceList{
				CPU:    "500m",
				Memory: "1Gi",
			},
		},
	}

	assert.Equal(t, "BCS-K8S-00001", config.ClusterID)
	assert.Equal(t, "default", config.Namespace)
	assert.Equal(t, "test-mysql", config.Name)
	assert.Equal(t, "root", config.Username)
	assert.Equal(t, "secret", config.Password)
	assert.Equal(t, "mydb", config.Database)
	assert.Equal(t, "mysql:8.0", config.Image)
	assert.Equal(t, "10Gi", config.StorageSize)
}

func TestNamespaceOutput(t *testing.T) {
	output := &NamespaceOutput{
		Name:              "test-namespace",
		CreationTimestamp: "2025-01-01T00:00:00Z",
		Status: UnifiedStatus{
			Ready:   true,
			Phase:   "Active",
			Message: "Namespace is active",
		},
	}

	assert.Equal(t, "test-namespace", output.Name)
	assert.Equal(t, "Active", output.Status.Phase)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "2025-01-01T00:00:00Z", output.CreationTimestamp)
}

func TestEtcdConfig(t *testing.T) {
	config := &EtcdConfig{
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "etcd",
		Replicas:    3,
		StorageSize: "1Gi",
		Image:       "quay.io/coreos/etcd:v3.6.0",
		Resources: &ResourceConfig{
			Requests: ResourceList{
				CPU:    "100m",
				Memory: "128Mi",
			},
		},
	}

	assert.Equal(t, "BCS-K8S-00001", config.ClusterID)
	assert.Equal(t, "default", config.Namespace)
	assert.Equal(t, "etcd", config.Name)
	assert.Equal(t, int32(3), config.Replicas)
	assert.Equal(t, "1Gi", config.StorageSize)
	assert.Equal(t, "100m", config.Resources.Requests.CPU)
}

func TestEtcdOutput(t *testing.T) {
	output := &EtcdOutput{
		Name:               "etcd",
		Namespace:          "default",
		ServiceName:        "etcd",
		HeadlessServiceDNS: "etcd.default.svc.cluster.local",
		ClientPort:         2379,
		PeerPort:           2380,
		MetricsPort:        8080,
		Replicas:           3,
		ReadyReplicas:      3,
		MemberEndpoints: []string{
			"etcd-0.etcd:2379",
			"etcd-1.etcd:2379",
			"etcd-2.etcd:2379",
		},
		Status: UnifiedStatus{
			Ready:   true,
			Phase:   "Ready",
			Message: "all members are ready",
		},
	}

	assert.Equal(t, "etcd", output.Name)
	assert.Equal(t, "default", output.Namespace)
	assert.Equal(t, "etcd", output.ServiceName)
	assert.Equal(t, "etcd.default.svc.cluster.local", output.HeadlessServiceDNS)
	assert.Equal(t, int32(2379), output.ClientPort)
	assert.Equal(t, int32(3), output.ReadyReplicas)
	assert.Len(t, output.MemberEndpoints, 3)
	assert.True(t, output.Status.Ready)
}

func TestMySQLOutput(t *testing.T) {
	output := &MySQLOutput{
		Name:          "test-mysql",
		Namespace:     "default",
		Host:          "test-mysql-pxc.default.svc.cluster.local",
		Port:          3306,
		Replicas:      3,
		ReadyReplicas: 3,
		Status: UnifiedStatus{
			Ready:   true,
			Phase:   "ready",
			Message: "MySQL cluster is ready",
		},
	}

	assert.Equal(t, "test-mysql", output.Name)
	assert.Equal(t, "ready", output.Status.Phase)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, int32(3306), output.Port)
	assert.Equal(t, int32(3), output.ReadyReplicas)
}

func TestHealthCheckResult(t *testing.T) {
	result := &HealthCheckResult{
		Healthy: true,
		Status:  "healthy",
		Message: "All checks passed",
		Details: map[string]string{
			"ready_replicas": "3",
			"total_replicas": "3",
		},
	}

	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
	assert.Equal(t, "3", result.Details["ready_replicas"])
}

func TestMySQLDeriveConfig(t *testing.T) {
	config := &MySQLDeriveConfig{
		ClusterID:    "BCS-K8S-00001",
		Namespace:    "default",
		ParentName:   "parent-mysql",
		DatabaseName: "test-db",
		Username:     "test-user",
		Password:     "test-pass",
	}

	assert.Equal(t, "BCS-K8S-00001", config.ClusterID)
	assert.Equal(t, "test-db", config.DatabaseName)
	assert.Equal(t, "test-user", config.Username)
}

func TestInstanceTypeAndProviderConstants(t *testing.T) {
	assert.Equal(t, InstanceType("managed"), InstanceTypeManaged)
	assert.Equal(t, InstanceType("imported"), InstanceTypeImported)
	assert.Equal(t, InstanceType("derived"), InstanceTypeDerived)
	assert.Equal(t, ProviderType("system"), ProviderSystem)
	assert.Equal(t, ProviderType("dbm"), ProviderDBM)
}

func TestClusterConfig(t *testing.T) {
	c := &ClusterConfig{
		InstanceType: InstanceTypeImported,
		ClusterID:    "BCS-1",
		ClusterName:  "c1",
		Provider:     "tke",
		Region:       "ap-gz",
		VpcId:        "vpc-1",
		Status:       "running",
	}
	assert.Equal(t, InstanceTypeImported, c.InstanceType)
	assert.Equal(t, "BCS-1", c.ClusterID)
}

func TestHelmReleaseConfigAndOutput(t *testing.T) {
	cfg := &HelmReleaseConfig{
		ProjectCode: "proj", ClusterID: "BCS-1", Namespace: "ns",
		ReleaseName: "r1", Repository: "repo", Chart: "nginx", Version: "1.0",
		Values: "a: 1", Args: []string{"--wait"}, Operator: "op",
	}
	assert.Equal(t, "proj", cfg.ProjectCode)
	assert.Equal(t, "a: 1", cfg.Values)

	out := &HelmReleaseOutput{
		ReleaseName: "r1", Namespace: "ns", Revision: 3,
		Chart: "nginx", ChartVersion: "1.0", AppVersion: "1.2",
		Repo: "repo", Description: "d", Notes: "n", UpdateTime: "t",
		Status: UnifiedStatus{Ready: true, Phase: "deployed"},
	}
	assert.Equal(t, int64(3), out.Revision)
	assert.True(t, out.Status.Ready)
}

func TestUDNSConfigAndOutput(t *testing.T) {
	cfg := &UDNSConfig{
		BaseDomain: "example.com", SubDomain: "app", FullDomain: "app.example.com",
		Owner: "o", Description: "d", UTTL: 600, Operator: "op",
		Config:       []UDNSDomainConfig{{Content: "1.1.1.1", Route: "default", UType: 1}},
		BusinessName: "bn", BusinessGroup: "bg", BelongProduction: "yes", Environment: "test",
	}
	assert.Len(t, cfg.Config, 1)

	out := &UDNSOutput{
		FullDomain: cfg.FullDomain, Owner: cfg.Owner, UTTL: cfg.UTTL,
		Status: UnifiedStatus{Ready: true, Phase: "active"},
	}
	assert.True(t, out.Status.Ready)
}

func TestCLBConfigAndOutput(t *testing.T) {
	cfg := &CLBConfig{
		BkBizID: 100, Applicant: "a", Region: "r", Name: "lb1",
		CloudVpcID: "vpc", CloudSubnetID: "sub",
		Zones: []string{"z1", "z2"}, BackupZones: []string{"z3"},
		LoadBalancerPassToTarget: true,
		SLAType:                  "sla1", RequireCount: 1,
		Memo: "m", Remark: "rem", AutoRenew: true, TGWGroupName: "ziyan_mianliu",
		VipIsp: "CMCC", BandwidthPackageID: "bwp-123", BandwidthpkgSubType: "SINGLEISP",
		Vip: "1.2.3.4", CloudEipID: "eip-123",
	}
	assert.Equal(t, int64(100), cfg.BkBizID)
	assert.Equal(t, []string{"z1", "z2"}, cfg.Zones)
	assert.Equal(t, []string{"z3"}, cfg.BackupZones)
	assert.Equal(t, "CMCC", cfg.VipIsp)
	assert.Equal(t, "bwp-123", cfg.BandwidthPackageID)
	assert.Equal(t, "SINGLEISP", cfg.BandwidthpkgSubType)
	assert.Equal(t, "1.2.3.4", cfg.Vip)
	assert.Equal(t, "eip-123", cfg.CloudEipID)
	assert.True(t, cfg.AutoRenew)
	assert.Equal(t, "ziyan_mianliu", cfg.TGWGroupName)
	assert.Equal(t, "rem", cfg.Remark)

	out := &CLBOutput{
		ApplicationID: "app-1", ApplicationStatus: "done",
		LoadBalancerID: "lb-1",
		Status:         UnifiedStatus{Ready: true, Phase: "running"},
	}
	assert.Equal(t, "lb-1", out.LoadBalancerID)
}

func TestResourceQuotaConfig(t *testing.T) {
	q := &ResourceQuotaConfig{
		CPU: "1", Memory: "2Gi", Pods: "10", Storage: "20Gi",
		PVCs: "5", Services: "5", Secrets: "5", ConfigMaps: "5",
	}
	assert.Equal(t, "2Gi", q.Memory)
}
