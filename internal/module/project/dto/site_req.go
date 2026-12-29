package projectdto

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"net"
	"strings"

	"golang.org/x/net/idna"
)

// NormalizeDomain 统一规范化域名：去空白、去端口、去末尾根点、IDNA 转为小写 ASCII，拒绝通配符与非法主机名。
func NormalizeDomain(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("域名不能为空")
	}
	if strings.ContainsAny(s, "/?#@\\ \t\r\n") {
		return "", fmt.Errorf("域名包含非法字符: %q", raw)
	}
	host := s
	if h, _, err := net.SplitHostPort(s); err == nil {
		host = h
	} else if strings.Count(s, ":") > 0 {
		return "", fmt.Errorf("域名格式非法: %q", raw)
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", fmt.Errorf("域名不能为空")
	}
	if strings.Contains(host, "*") {
		return "", fmt.Errorf("不支持通配域名: %q", raw)
	}
	if ip := net.ParseIP(host); ip != nil {
		return "", fmt.Errorf("域名不能是 IP 地址: %q", raw)
	}
	ascii, err := idna.Lookup.ToASCII(host)
	if err != nil {
		return "", fmt.Errorf("域名 IDNA 转换失败 (%q): %w", raw, err)
	}
	ascii = strings.ToLower(strings.TrimSuffix(ascii, "."))
	if len(ascii) == 0 || len(ascii) > 253 {
		return "", fmt.Errorf("域名长度超出限制: %q", raw)
	}
	if !strings.Contains(ascii, ".") && ascii != "localhost" {
		return "", fmt.Errorf("请输入完整的域名（如 example.com 或 shop.example.com）: %q", raw)
	}
	for _, label := range strings.Split(ascii, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", fmt.Errorf("域名标签长度非法: %q", raw)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("域名标签不能以连字符开头或结尾: %q", raw)
		}
		for i := 0; i < len(label); i++ {
			ch := label[i]
			if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-') {
				return "", fmt.Errorf("域名包含非法字符: %q", raw)
			}
		}
	}
	return ascii, nil
}

// SiteCreateReq 创建新站点请求（非工程初始草稿站必须提供具体主域名）。
type SiteCreateReq struct {
	ProjectID     string          `json:"projectId" validate:"required"`
	Code          string          `json:"code" validate:"required"`
	Name          string          `json:"name" validate:"required"`
	PrimaryDomain string          `json:"primaryDomain" validate:"required"`
	DefaultLang   string          `json:"defaultLang"`
	EnabledLangs  []string        `json:"enabledLangs"`
	ThemeID       string          `json:"themeId"` // 仅创建时读取一次皮肤外观并拷贝，不建立关联
	Appearance    json.RawMessage `json:"appearance"`
	Settings      json.RawMessage `json:"settings"`
}

// SiteUpdateReq 更新站点基本信息/设置/语言请求。
type SiteUpdateReq struct {
	ID              string          `json:"id" validate:"required"`
	ProjectID       string          `json:"projectId" validate:"required"`
	Name            string          `json:"name"`
	DefaultLang     string          `json:"defaultLang"`
	EnabledLangs    []string        `json:"enabledLangs"`
	Settings        json.RawMessage `json:"settings"`
	ExpectedVersion int64           `json:"expectedVersion"`
}

// SiteAppearanceApplyReq 显式替换站点外观（拷贝皮肤值，不保存 themeId）。
type SiteAppearanceApplyReq struct {
	SiteID          string          `json:"siteId" validate:"required"`
	ProjectID       string          `json:"projectId" validate:"required"`
	ThemeID         string          `json:"themeId"`
	Appearance      json.RawMessage `json:"appearance"`
	ExpectedVersion int64           `json:"expectedVersion"`
}

// SiteDomainBindReq 为站点绑定新域名或别名。
type SiteDomainBindReq struct {
	ProjectID string `json:"projectId" validate:"required"`
	SiteID    string `json:"siteId" validate:"required"`
	Domain    string `json:"domain" validate:"required"`
	IsPrimary bool   `json:"isPrimary"`
}

// SiteCreateForm 后台站点创建表单。
type SiteCreateForm struct {
	ProjectID     string `form:"projectId"`
	Code          string `form:"code"`
	Name          string `form:"name"`
	PrimaryDomain string `form:"primaryDomain"`
	ThemeID       string `form:"themeId"`
	DefaultLang   string `form:"defaultLang"`
	EnabledLangs  string `form:"enabledLangs"`
}

// SiteUpdateForm 后台编辑站点基本信息与语言表单。
type SiteUpdateForm struct {
	ProjectID       string `form:"projectId"`
	SiteID          string `form:"siteId"`
	Name            string `form:"name"`
	SiteDesc        string `form:"siteDesc"`
	DefaultLang     string `form:"defaultLang"`
	EnabledLangs    string `form:"enabledLangs"`
	ExpectedVersion int64  `form:"expectedVersion"`
}

// SiteActionForm 后台站点启停/默认切换/域名操作表单。
type SiteActionForm struct {
	ProjectID string `form:"projectId"`
	SiteID    string `form:"siteId"`
	Domain    string `form:"domain"`
	IsPrimary string `form:"isPrimary"`
}

// SiteThemeForm 仅接受显式主题与打开抽屉时的站点版本，不能用空选择清空站点。
type SiteThemeForm struct {
	ProjectID       string `form:"projectId" binding:"required,uuid"`
	SiteID          string `form:"siteId" binding:"required,uuid"`
	ThemeID         string `form:"themeId" binding:"required,uuid"`
	ExpectedVersion int64  `form:"expectedVersion" binding:"required,min=1"`
}

// SiteQuery 的工程在新建和列表页可省略，站点路径参数仍由路由提供。
type SiteQuery struct {
	ProjectID string `form:"projectId"`
	SiteID    string `form:"siteId"`
}
