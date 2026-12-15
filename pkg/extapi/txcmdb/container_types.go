package txcmdb

import "context"

// ContainerClient 提供沙箱容器固资查询、创建及回收所需接口。
type ContainerClient interface {
	QueryContainer(ctx context.Context, assetID string) (*Container, error)
	QueryHostAsset(ctx context.Context, ip string) (string, error)
	AddContainer(ctx context.Context, req AddContainerRequest) (*Container, error)
	BindIPv4(ctx context.Context, ip, assetID, operator string) error
	UnbindIPv4(ctx context.Context, ip, assetID, operator string) error
	DeleteContainer(ctx context.Context, serverID int64, assetID, operator string) error
}

// Container 容器固资及其内网 IPv4 地址。
type Container struct {
	ServerID int64
	AssetID  string
	IPs      []string
}

// AddContainerRequest 创建容器固资所需参数，业务及维护部门由装配方提供。
type AddContainerRequest struct {
	AssetID                 string
	ParentAssetID           string
	DeviceClass             string
	Operator                string
	OSName                  string
	OSKernelVersion         string
	BusinessLevel3ID        int64
	MaintenanceDepartmentID int
}

type containerEnvelope[T any] struct {
	Code string `json:"code"`
	Data *T     `json:"data"`
}

type containerQueryData[T any] struct {
	List []*T `json:"list"`
}

type containerRecord struct {
	ServerID int64       `json:"serverId"`
	AssetID  string      `json:"serverAssetId"`
	IPs      []*ipv4Info `json:"innerServerIpv4"`
}

type ipv4Info struct {
	IP string `json:"ip"`
}

type hostAssetRecord struct {
	AssetID string `json:"serverAssetId"`
}

type containerWriteData struct {
	ErrorRows int                  `json:"errorRows"`
	Result    []*containerWriteRow `json:"result"`
}

type containerWriteRow struct {
	Code string           `json:"code"`
	Data *containerRecord `json:"data"`
}

type containerQueryRequest struct {
	ResultColumn []string                  `json:"resultColumn"`
	Condition    map[string]assetCondition `json:"condition"`
}

type assetCondition struct {
	Operator string   `json:"operator"`
	Value    []string `json:"value"`
}

type containerWriteRequest[T any] struct {
	Reason    string `json:"reason"`
	Operator  string `json:"operator"`
	Data      []T    `json:"data,omitempty"`
	Condition []T    `json:"condition,omitempty"`
}

type addContainerRow struct {
	UUID                    string `json:"uuid"`
	ServerTypeID            string `json:"serverTypeId"`
	ServerStatusID          string `json:"serverStatusId"`
	ServerSN                string `json:"serverSn"`
	AssetID                 string `json:"serverAssetId"`
	RaidID                  int    `json:"raidId"`
	ParentAssetID           string `json:"parentServerAssetId"`
	OnshelfDate             string `json:"onshelfDate"`
	AlarmLevelID            string `json:"alarmLevelId"`
	AssetTypeID             string `json:"assetTypeId"`
	BusinessLevel3ID        int64  `json:"businessLevel3Id"`
	ClassifyLevelID         string `json:"classifyLevelId"`
	ImportantLevelID        string `json:"importantLevelId"`
	Maintainer              string `json:"maintainer"`
	MaintainerBak           string `json:"maintainerBak"`
	MaintenanceDepartmentID int    `json:"maintenanceDepartmentId"`
	Memo                    string `json:"memo"`
	ContainerModel          string `json:"containerModel"`
	OSKernelVersion         string `json:"osKernelVersion"`
	OSName                  string `json:"osName"`
}

type bindIPv4Row struct {
	UUID    string   `json:"uuid"`
	AssetID []string `json:"assetId"`
	IP      string   `json:"ip"`
}

type unbindIPv4Row struct {
	UUID          string   `json:"uuid"`
	AddressList   []string `json:"addressList"`
	AssetIDList   []string `json:"assetIdList"`
	IP            string   `json:"ip"`
	IPVersionEnum string   `json:"ipVersionEnum"`
	DeviceType    string   `json:"deviceType"`
}

type deleteContainerRow struct {
	UUID     string `json:"uuid"`
	ServerID int64  `json:"serverId"`
	AssetID  string `json:"serverAssetId"`
}
