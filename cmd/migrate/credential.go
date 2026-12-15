package main

import (
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const genericCredentialSchema = `{
  "type": "object",
  "required": ["value"],
  "properties": {
    "key": {
      "type": "string",
      "title": "密钥名",
      "description": "密钥标识名称"
    },
    "value": {
      "type": "string",
      "title": "密钥值",
      "description": "密钥值",
      "sensitive": true
    }
  }
}`

const rainbowCredentialSchema = `{
  "type": "object",
  "required": ["user_id", "user_key"],
  "properties": {
    "user_id": {
      "type": "string",
      "title": "User ID",
      "description": "七彩石 User ID"
    },
    "user_key": {
      "type": "string",
      "title": "User Key",
      "description": "七彩石 User Key",
      "sensitive": true
    }
  }
}`

// seedCredentialTypes 幂等插入 generic、rainbow 等内置凭证类型，供 e2e 与本地开发使用。
func seedCredentialTypes(db *gorm.DB) error {
	generic := &model.CredentialType{
		Code:        model.CredTypeGeneric,
		Name:        "通用密钥",
		Description: "通用密钥/Token凭证",
		Provider:    "",
		Schema:      model.JSON(genericCredentialSchema),
		Icon:        "/icons/key.svg",
		IsSystem:    true,
	}
	result := db.Where("code = ?", generic.Code).FirstOrCreate(generic)
	if result.Error != nil {
		return result.Error
	}

	rainbow := &model.CredentialType{
		Code:        model.CredTypeRainbow,
		Name:        "七彩石",
		Description: "七彩石 Admin API 鉴权凭证",
		Provider:    "internal",
		Schema:      model.JSON(rainbowCredentialSchema),
		Icon:        "/icons/rainbow.svg",
		IsSystem:    true,
	}
	result = db.Where("code = ?", rainbow.Code).FirstOrCreate(rainbow)
	return result.Error
}
