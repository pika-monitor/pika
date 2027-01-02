package config

import (
	"fmt"
	"strings"
)

// AppConfig 应用配置
type AppConfig struct {
	JWT             JWTConfig          `json:"JWT"`
	Users           map[string]string  `json:"Users"`           // 用户名 -> bcrypt加密的密码
	OIDC            *OIDCConfig        `json:"OIDC"`            // OIDC配置（可选）
	GitHub          *GitHubOAuthConfig `json:"GitHub"`          // GitHub OAuth配置（可选）
	Passkey         *PasskeyConfig     `json:"Passkey"`         // Passkey (WebAuthn) 配置（可选）
	GeoIP           *GeoIPConfig       `json:"GeoIP"`           // GeoIP配置（可选）
	VictoriaMetrics *VMConfig          `json:"VictoriaMetrics"` // VictoriaMetrics配置（可选）
	Theme           *ThemeConfig       `json:"Theme"`           // 主题系统配置（可选）
}

// PasskeyConfig Passkey (WebAuthn) 认证配置
type PasskeyConfig struct {
	Enabled           *bool    `json:"Enabled"`           // 是否启用 Passkey（默认启用）
	RPDisplayName     string   `json:"RPDisplayName"`     // 显示名称（默认 "Pika Monitor"）
	RPID              string   `json:"RPID"`              // Relying Party ID（建议显式配置，留空时从 RPOrigins 或可信配置推导）
	RPOrigins         []string `json:"RPOrigins"`         // 允许的 Origin 列表（生产环境强烈建议显式配置 HTTPS Origin）
	TrustedProxies    []string `json:"TrustedProxies"`    // 受信任的反向代理 IP/CIDR 列表（仅命中时才信任代理覆盖后的 X-Forwarded-* 头）
	RecentAuthMinutes int      `json:"RecentAuthMinutes"` // 敏感操作（绑定/删除 Passkey）要求的近期认证时间窗口（分钟，默认 15）
	AllowOIDC         bool     `json:"AllowOIDC"`         // 是否允许 OIDC 用户绑定与登录 Passkey（默认 false，因无法自动同步外部 IdP 单用户撤权）
	AllowedOIDCUsers  []string `json:"AllowedOIDCUsers"`  // 启用 AllowOIDC 时的用户名白名单（建议配置，用于单用户撤权控制）
}

// ThemeConfig 可安装主题系统配置。
type ThemeConfig struct {
	Dir string `json:"Dir"`
}

// JWTConfig JWT配置
type JWTConfig struct {
	Secret       string `json:"Secret"`
	ExpiresHours int    `json:"ExpiresHours"`
}

// OIDCConfig OIDC认证配置
type OIDCConfig struct {
	Enabled      bool   `json:"Enabled"`      // 是否启用OIDC
	Issuer       string `json:"Issuer"`       // OIDC Provider的Issuer URL
	ClientID     string `json:"ClientID"`     // Client ID
	ClientSecret string `json:"ClientSecret"` // Client Secret
	RedirectURL  string `json:"RedirectURL"`  // 回调URL
}

// Validate 校验启用 OIDC 所需的静态配置。
// Provider 是否可访问属于运行时状态，不应在应用启动阶段参与配置有效性判断。
func (c *OIDCConfig) Validate() error {
	if c == nil || !c.Enabled {
		return nil
	}

	missing := make([]string, 0, 4)
	if strings.TrimSpace(c.Issuer) == "" {
		missing = append(missing, "Issuer")
	}
	if strings.TrimSpace(c.ClientID) == "" {
		missing = append(missing, "ClientID")
	}
	if strings.TrimSpace(c.ClientSecret) == "" {
		missing = append(missing, "ClientSecret")
	}
	if strings.TrimSpace(c.RedirectURL) == "" {
		missing = append(missing, "RedirectURL")
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少必要配置: %s", strings.Join(missing, ", "))
	}

	return nil
}

// GitHubOAuthConfig GitHub OAuth认证配置
type GitHubOAuthConfig struct {
	Enabled      bool     `json:"Enabled"`      // 是否启用GitHub登录
	ClientID     string   `json:"ClientID"`     // GitHub OAuth App Client ID
	ClientSecret string   `json:"ClientSecret"` // GitHub OAuth App Client Secret
	RedirectURL  string   `json:"RedirectURL"`  // 回调URL
	AllowedUsers []string `json:"AllowedUsers"` // 允许登录的GitHub用户名白名单（为空则允许所有用户）
}

// GeoIPConfig GeoIP配置
type GeoIPConfig struct {
	Enabled    bool   `json:"Enabled"`    // 是否启用GeoIP查询
	DBPath     string `json:"DBPath"`     // GeoIP数据库文件路径（如：GeoLite2-City.mmdb）
	DBLanguage string `json:"DBLanguage"` // 数据库语言（如：zh-CN、en）
}

// VMConfig VictoriaMetrics配置
type VMConfig struct {
	Enabled       bool   `json:"Enabled"`       // 是否启用VictoriaMetrics
	URL           string `json:"URL"`           // VictoriaMetrics地址
	RetentionDays int    `json:"RetentionDays"` // 数据保留天数（用于文档说明）
	WriteTimeout  int    `json:"WriteTimeout"`  // 写入超时（秒）
	QueryTimeout  int    `json:"QueryTimeout"`  // 查询超时（秒）
}
