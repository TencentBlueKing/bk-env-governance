# 容器固资接口

需求：139382641。现有 `NewClient(Config, *zap.Logger) *Client` 同时实现 `ContainerClient`，不改变二级业务查询行为。

## 调用契约

- `QueryContainer(ctx, assetID)`：按固资号查询容器，不存在返回 `nil, nil`。
- `QueryHostAsset(ctx, ip)`：按母机 IPv4 查询虚拟机固资号，要求唯一非空结果。
- `AddContainer(ctx, AddContainerRequest)`：创建容器固资，业务三级 ID、维护部门、型号和操作系统字段由调用方提供。
- `BindIPv4`、`UnbindIPv4`：绑定或解绑指定 IP 与固资；解绑同时指定 `addressList`、`assetIdList`。
- `DeleteContainer`：按服务器 ID 和固资号删除。
- `AssetIDForIP`：使用 `TDKIEG` 前缀及各段三位补零，由 IP 确定性生成固资号。

所有响应校验字符串业务码 `"0"`；写响应另校验 `errorRows` 为 0 且仅一行结果码为 `"0"`。

固资号由 IP 确定生成，调用方以"先查询、不存在再创建"保证重入幂等，不依赖额外的归属标记。

## 协议依据

路径、签名及请求/响应结构依据内部 CMDB 参考实现的 `internal/tcmdb/client.go`、`type.go`、`utils.go`，固资号前缀依据同项目 `pkg/types/types.go`。真实固资系统权限与字典值须在非生产环境验证。
