package esdbm

// dbmESManagedInputSchemaJSON 托管创建表单骨架，只含静态字段。
// bk_biz_id、spec、spec_detail 与各角色自定义规格字段由 dbmESManagedInputSchema 注入。
const dbmESManagedInputSchemaJSON = `{
  "type": "object",
  "required": ["bk_biz_id", "db_app_abbr", "cluster_name", "db_version", "spec"],
  "ui:order": [
    "bk_biz_id", "spec", "spec_detail", "db_version", "db_app_abbr", "cluster_name",
    "remark", "bk_cloud_id", "city_code", "master_spec_id", "master_count", "hot_spec_id", "hot_count",
    "cold_spec_id", "cold_count", "client_spec_id", "client_count"
  ],
  "properties": {
    "db_app_abbr": {
      "type": "string",
      "title": "业务缩写",
      "description": "业务英文缩写",
      "ui:rules": ["required"]
    },
    "cluster_name": {
      "type": "string",
      "title": "集群名称",
      "description": "ES 集群名称",
      "ui:rules": ["required"]
    },
    "db_version": {
      "type": "string",
      "title": "ES版本",
      "enum": ["7.10.2", "7.14.2", "8.15.1", "9.4.3"],
      "default": "7.14.2"
    },
    "bk_cloud_id": {
      "type": "integer",
      "title": "云区域",
      "default": 0
    },
    "city_code": {
      "type": "string",
      "title": "地域",
      "description": "留空则不指定地域",
      "default": ""
    },
    "remark": {
      "type": "string",
      "title": "申请备注",
      "description": "填写业务用途、扩容或迁移原因等信息，将写入 DBM 工单 remark 字段。",
      "maxLength": 200,
      "ui:component": {
        "placeholder": "可填写申请备注（不超过 200 字符）"
      }
    }
  }
}`

// dbmESCustomSpecFieldSchemaJSON 仅在 spec == "__custom__" 时展示的自定义规格字段，各角色仅 title 不同。
const dbmESCustomSpecFieldSchemaJSON = `{
  "type": "integer",
  "title": "",
  "default": 0,
  "ui:reactions": [
    {
      "lifetime": "init",
      "then": { "state": { "visible": "{{ $rootData.spec === \"__custom__\" }}" } }
    },
    {
      "source": ["spec"],
      "then": { "state": { "visible": "{{ $dep[0].value === \"__custom__\" }}" } }
    }
  ]
}`

// dbmESRuntimeSchemaJSON 删除/查询/健康检查类操作的入参 schema，运行期标识由插件自行补齐。
const dbmESRuntimeSchemaJSON = `{
  "type": "object"
}`

const dbmESOutputSchemaJSON = `{
  "type": "object",
  "properties": {
    "cluster_id": { "type": "string", "description": "DBM 集群 ID" },
    "domain": { "type": "string", "description": "访问域名" },
    "port": { "type": "integer", "description": "访问端口" },
    "version": { "type": "string", "description": "ES 版本" },
    "bk_biz_id": { "type": "integer", "description": "所属业务 ID" },
    "create_time": { "type": "string", "description": "创建时间" },
    "ticket_id": { "type": "string", "description": "关联工单 ID" },
    "ticket_url": { "type": "string", "description": "DBM 单据详情链接" },
    "remark": { "type": "string", "description": "申请备注" },
    "status": {
      "type": "object",
      "properties": {
        "ready": { "type": "boolean" },
        "phase": { "type": "string" },
        "message": { "type": "string" }
      }
    }
  }
}`
