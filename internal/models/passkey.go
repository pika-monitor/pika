package models

// PasskeyCredential 管理后台用户绑定的 Passkey (WebAuthn) 凭据
type PasskeyCredential struct {
	ID             string `gorm:"primaryKey" json:"id"`                      // 记录 UUID
	UserHandle     string `gorm:"index;not null" json:"-"`                   // 稳定、不可复用的内部 WebAuthn User Handle (UUID)
	AuthSource     string `gorm:"index;not null" json:"authSource"`          // 认证来源: local, oidc, github
	Username       string `gorm:"index;not null" json:"username"`            // 所属用户名
	Name           string `gorm:"not null" json:"name"`                      // 凭据备注名称
	CredentialID   string `gorm:"uniqueIndex;not null" json:"credentialId"`  // Base64URL 编码的 Credential ID
	CredentialJSON string `gorm:"type:text;not null" json:"-"`               // go-webauthn Credential 序列化 JSON
	Transports     string `gorm:"type:text" json:"transports"`               // JSON 数组，如 ["internal","hybrid"]
	BackupEligible bool   `json:"backupEligible"`                            // 是否支持同步备份
	BackupState    bool   `json:"backupState"`                               // 是否已同步备份
	LastUsedAt     int64  `json:"lastUsedAt"`                                // 最后使用时间（毫秒时间戳）
	CreatedAt      int64  `json:"createdAt"`                                 // 创建时间（毫秒时间戳）
	UpdatedAt      int64  `json:"updatedAt" gorm:"autoUpdateTime:milli"`     // 更新时间（毫秒时间戳）
}

func (PasskeyCredential) TableName() string {
	return "passkey_credentials"
}
