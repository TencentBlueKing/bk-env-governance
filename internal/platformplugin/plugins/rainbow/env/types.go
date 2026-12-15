package env

const rainbowEnvCreateInputSchemaJSON = `{
  "type": "object",
  "required": ["app_id", "env_name", "env_type"],
  "ui:order": ["app_id", "env_name", "env_type", "env_desc"],
  "properties": {
    "app_id": {
      "type": "string",
      "title": "项目 ID",
      "description": "所属七彩石项目 app_id",
      "ui:rules": ["required"]
    },
    "env_name": {
      "type": "string",
      "title": "环境名",
      "description": "七彩石环境名称，同一项目下不可重复",
      "ui:rules": ["required"]
    },
    "env_type": {
      "type": "string",
      "title": "环境类型",
      "description": "七彩石环境类型",
      "ui:rules": ["required"],
      "enum": ["DEVELOPMENT", "TESTING", "STAGING", "PRODUCTION"]
    },
    "env_desc": {
      "type": "string",
      "title": "环境描述",
      "description": "环境描述（可选）",
      "default": ""
    }
  }
}`

const rainbowEnvIdentifierSchemaJSON = `{
  "type": "object",
  "properties": {
    "app_id": {
      "type": "string",
      "title": "项目 ID",
      "description": "七彩石 app_id"
    },
    "env_name": {
      "type": "string",
      "title": "环境名",
      "description": "七彩石环境名"
    }
  }
}`

const rainbowEnvOutputSchemaJSON = `{
  "type": "object",
  "properties": {
    "app_id": {
      "type": "string",
      "description": "所属七彩石项目 ID"
    },
    "env_name": {
      "type": "string",
      "description": "环境名"
    },
    "env_type": {
      "type": "string",
      "description": "环境类型"
    },
    "env_desc": {
      "type": "string",
      "description": "环境描述"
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
