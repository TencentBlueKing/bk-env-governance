package app

const (
	pullSwitchOpen  = "PULLSWITCH_OPEN"
	pullSwitchClose = "PULLSWITCH_CLOSE"
)

const rainbowAppCreateInputSchemaJSON = `{
  "type": "object",
  "required": ["app_name"],
  "ui:order": ["app_name", "project_managers", "description", "pull_switch"],
  "properties": {
    "app_name": {
      "type": "string",
      "title": "项目名称",
      "description": "七彩石项目名称，同空间同环境建议避免重复",
      "ui:rules": ["required"]
    },
    "project_managers": {
      "type": "string",
      "title": "项目负责人",
      "description": "选填。多个负责人用英文分号（;）分隔；未填写时，创建者即为负责人。",
      "default": ""
    },
    "description": {
      "type": "string",
      "title": "描述",
      "description": "项目描述",
      "default": ""
    },
    "pull_switch": {
      "type": "string",
      "title": "拉取开关",
      "description": "配置拉取开关",
      "default": "PULLSWITCH_OPEN",
      "enum": ["PULLSWITCH_OPEN", "PULLSWITCH_CLOSE"]
    }
  }
}`

const rainbowAppIdentifierSchemaJSON = `{
  "type": "object",
  "properties": {
    "app_id": {
      "type": "string",
      "title": "项目 ID",
      "description": "七彩石 app_id"
    }
  }
}`

const rainbowAppOutputSchemaJSON = `{
  "type": "object",
  "properties": {
    "app_id": {
      "type": "string",
      "description": "七彩石项目 ID"
    },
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
