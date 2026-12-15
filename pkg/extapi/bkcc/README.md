# 独立主机查询

需求：139382641。`NewHostClient(*gateway.Client) HostClient` 提供 `ListHostsByIP(ctx, ip) ([]Host, error)`，不扩展既有业务搜索 `Client`。`Host` 包含 `ID int64`、`IP string`、`AssetID string`。

## 调用契约

请求 POST `/api/v3/hosts/list_hosts_without_app`，字段 `bk_host_id`、`bk_host_innerip`、`bk_asset_id`，通过 `host_property_filter` 的 `equal` 规则精确筛选 IP。

该路径与业务查询 `/api/v3/biz/search/0` 一样只校验应用，`bk_username` 仅作操作人，不要求用户凭证，适用于后台任务。资源未在网关公开申请列表中，需由 bk-cmdb 网关管理员为调用方应用（如 `bk-env`）授权，否则返回 403 `APP_NO_PERMISSION`。

`/api/v3/open/hosts/list_hosts_without_app`（公开资源 `open_list_hosts_without_biz`）开启用户认证，仅传 `bk_username` 会返回 400 `the user indicated by bk_username is not verified`，后台任务不可用。

`result` 为 true 且 `code` 为 0 时返回 `data.info`；HTTP 非 2xx 返回 `gateway.HTTPError`。主机是否与交付资产一致由调用方按固资号判断。

## 协议依据与缺口

请求规则和响应形状参考 `bcs-docker-server-v2/internal/bkapi/bkcc/cmdb.go`、`types.go`。资源路径已在 `bk-cmdb.apigw.example.com/prod` 确认。
