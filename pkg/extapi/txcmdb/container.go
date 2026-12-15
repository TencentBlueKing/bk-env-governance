package txcmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

const (
	pathQueryContainer  = "/cmdb-service-federal-query/queryContainerByBaseCondition"
	pathQueryHostAsset  = "/cmdb-service-federal-query/queryVirtualMachineByBaseCondition"
	pathAddContainer    = "/cmdb-service-container-domain/addContainer"
	pathBindIPv4        = "/cmdb-service-network-domain/addIpv4EquipmentRelationForBG"
	pathUnbindIPv4      = "/cmdb-service-network-domain/deleteIpv4EquipmentRelationForBG"
	pathDeleteContainer = "/cmdb-service-container-domain/deleteContainer"
	createContainerMemo = "创建docker虚拟机"
	fieldServerAssetID  = "serverAssetId"
)

var _ ContainerClient = (*Client)(nil)

// AssetIDForIP 将合法 IPv4 转为 TDKIEG 前缀、各段补齐三位的固资号。
// 空值、IPv6（包括映射地址）及非标准 IPv4 返回错误。
func AssetIDForIP(ip string) (string, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !addr.Is4() {
		return "", fmt.Errorf("txcmdb: ip 必须是合法 IPv4")
	}
	octets := addr.As4()
	return fmt.Sprintf("TDKIEG%03d%03d%03d%03d", octets[0], octets[1], octets[2], octets[3]), nil
}

// QueryContainer 按固资号精确查询容器，不存在时返回 nil, nil。
func (c *Client) QueryContainer(ctx context.Context, assetID string) (*Container, error) {
	body := containerQueryRequest{
		ResultColumn: []string{"serverId", fieldServerAssetID, "innerServerIpv4"},
		Condition:    map[string]assetCondition{fieldServerAssetID: {Operator: "IN", Value: []string{assetID}}},
	}
	var data containerQueryData[containerRecord]
	if err := c.containerPost(ctx, pathQueryContainer, body, &data); err != nil {
		return nil, err
	}
	if len(data.List) == 0 {
		return nil, nil
	}
	return data.List[0].toContainer(), nil
}

// QueryHostAsset 按母机 IPv4 查询虚拟机固资号。
func (c *Client) QueryHostAsset(ctx context.Context, ip string) (string, error) {
	body := containerQueryRequest{
		ResultColumn: []string{fieldServerAssetID},
		Condition:    map[string]assetCondition{"serverIp": {Operator: "IN", Value: []string{ip}}},
	}
	var data containerQueryData[hostAssetRecord]
	if err := c.containerPost(ctx, pathQueryHostAsset, body, &data); err != nil {
		return "", err
	}
	if len(data.List) != 1 || data.List[0].AssetID == "" {
		return "", fmt.Errorf("txcmdb: 母机 %s 固资查询必须返回唯一记录", ip)
	}
	return data.List[0].AssetID, nil
}

// AddContainer 创建容器固资。
func (c *Client) AddContainer(ctx context.Context, req AddContainerRequest) (*Container, error) {
	body := containerWriteRequest[addContainerRow]{
		Reason: createContainerMemo, Operator: req.Operator,
		Data: []addContainerRow{{
			UUID: uuid.NewString(), ServerTypeID: "18", ServerStatusID: "16", // QC_Docker 及参考状态。
			ServerSN: req.AssetID + "SN", AssetID: req.AssetID, RaidID: 1,
			ParentAssetID: req.ParentAssetID, OnshelfDate: time.Now().Format("2006-01-02"),
			AlarmLevelID: "5", AssetTypeID: "1", BusinessLevel3ID: req.BusinessLevel3ID,
			ClassifyLevelID: "3", ImportantLevelID: "2", Maintainer: req.Operator, MaintainerBak: req.Operator,
			MaintenanceDepartmentID: req.MaintenanceDepartmentID, Memo: createContainerMemo,
			ContainerModel: req.DeviceClass, OSKernelVersion: req.OSKernelVersion, OSName: req.OSName,
		}},
	}
	row, err := c.containerWrite(ctx, pathAddContainer, body)
	if err != nil {
		return nil, err
	}
	if row.Data == nil {
		return nil, fmt.Errorf("txcmdb %s: 缺少创建结果", pathAddContainer)
	}
	return row.Data.toContainer(), nil
}

// BindIPv4 将 IPv4 绑定到指定固资。
func (c *Client) BindIPv4(ctx context.Context, ip, assetID, operator string) error {
	_, err := c.containerWrite(ctx, pathBindIPv4, containerWriteRequest[bindIPv4Row]{
		Reason: "新增IPV4 IP与设备绑定关系for bg", Operator: operator,
		Data: []bindIPv4Row{{UUID: uuid.NewString(), AssetID: []string{assetID}, IP: ip}},
	})
	return err
}

// UnbindIPv4 解绑指定 IP 与固资。
func (c *Client) UnbindIPv4(ctx context.Context, ip, assetID, operator string) error {
	_, err := c.containerWrite(ctx, pathUnbindIPv4, containerWriteRequest[unbindIPv4Row]{
		Reason: "解绑docker虚拟机IP地址", Operator: operator,
		Condition: []unbindIPv4Row{{
			UUID: uuid.NewString(), AddressList: []string{ip}, AssetIDList: []string{assetID},
			IP: ip, IPVersionEnum: "IPV4", DeviceType: "SERVER",
		}},
	})
	return err
}

// DeleteContainer 删除指定服务器 ID 和固资。
func (c *Client) DeleteContainer(ctx context.Context, serverID int64, assetID, operator string) error {
	_, err := c.containerWrite(ctx, pathDeleteContainer, containerWriteRequest[deleteContainerRow]{
		Reason: "删除docker虚拟机", Operator: operator,
		Condition: []deleteContainerRow{{UUID: uuid.NewString(), ServerID: serverID, AssetID: assetID}},
	})
	return err
}

func (c *Client) containerPost(ctx context.Context, path string, body, data any) error {
	req := c.resty.R().SetContext(ctx).SetBody(body)
	for key, value := range signHeaders(c.appID, c.appKey) {
		req.SetHeader(key, value)
	}
	resp, err := req.Post(path)
	if err != nil {
		return fmt.Errorf("txcmdb %s: 请求失败: %w", path, err)
	}
	if !resp.IsSuccess() {
		return fmt.Errorf("txcmdb %s: HTTP %d", path, resp.StatusCode())
	}
	var envelope containerEnvelope[json.RawMessage]
	if err := json.Unmarshal(resp.Body(), &envelope); err != nil {
		return fmt.Errorf("txcmdb %s: 响应格式错误: %w", path, err)
	}
	if envelope.Code != "0" || envelope.Data == nil {
		return fmt.Errorf("txcmdb %s: 业务失败 code=%s", path, envelope.Code)
	}
	if err := json.Unmarshal(*envelope.Data, data); err != nil {
		return fmt.Errorf("txcmdb %s: data 格式错误: %w", path, err)
	}
	return nil
}

func (c *Client) containerWrite(ctx context.Context, path string, body any) (*containerWriteRow, error) {
	var data containerWriteData
	if err := c.containerPost(ctx, path, body, &data); err != nil {
		return nil, err
	}
	if data.ErrorRows != 0 || len(data.Result) != 1 || data.Result[0].Code != "0" {
		return nil, fmt.Errorf("txcmdb %s: 写入失败 errorRows=%d", path, data.ErrorRows)
	}
	return data.Result[0], nil
}

func (r *containerRecord) toContainer() *Container {
	container := &Container{ServerID: r.ServerID, AssetID: r.AssetID}
	for _, item := range r.IPs {
		container.IPs = append(container.IPs, item.IP)
	}
	return container
}
