package publish

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

func manifestDir(lang string) string {
	return dirAttr(lang)
}

const (
	ManifestSchemaVersion = 1

	SourceTypePage = "page"

	SourceTypePresentation = "presentation"
)

type Dependency struct {
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	Revision string `json:"revision"`
}

type Manifest struct {
	ManifestSchemaVersion     int    `json:"manifestSchemaVersion"`
	PageDocumentSchemaVersion int    `json:"pageDocumentSchemaVersion"`
	CompilerVersion           string `json:"compilerVersion"`
	SourceID                  string `json:"sourceId"`
	SourceType                string `json:"sourceType"`
	CanonicalPath             string `json:"canonicalPath"`
	SourceHash                string `json:"sourceHash"`
	BuildInputHash            string `json:"buildInputHash"`

	Lang string `json:"lang,omitempty"`

	Dir string `json:"dir,omitempty"`

	SiteLangs []string `json:"siteLangs,omitempty"`

	SiteDefaultLang string `json:"siteDefaultLang,omitempty"`

	References *ReferenceSnapshot      `json:"references,omitempty"`
	Forms      map[string]FormContract `json:"forms,omitempty"`

	Dependencies []Dependency      `json:"dependencies"`
	Files        map[string]string `json:"files"`
	// 只登记编码能力，压缩器生成的派生字节不参与内容哈希。旧产物没有该字段。
	HTMLBrotli bool `json:"htmlBrotli,omitempty"`

	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`

	Access *ManifestAccess `json:"access,omitempty"`
}

const (
	DependencyKindI18N = "i18n"
)

// I18NDependencyKey 是「整站词条」粗粒度依赖键。
//
// 只在无法逐 key 采集时使用（旧产物、保守失效）；新构建一律按 I18nKeyDependency 登记。
const I18NDependencyKey = "i18n:site"

func I18NDependency(revision string) Dependency {
	return Dependency{Kind: DependencyKindI18N, Key: I18NDependencyKey, Revision: revision}
}

// I18nKeyDependencyPrefix 是逐 key 依赖键前缀：i18n:key:<item_key>。
const I18nKeyDependencyPrefix = "i18n:key:"

// I18nKeyDependencyKey 返回某条系统词条的依赖键。
func I18nKeyDependencyKey(key string) string {
	return I18nKeyDependencyPrefix + key
}

// I18nKeyDependency 是构建期实际取过的一条系统词条依赖。
func I18nKeyDependency(key, revision string) Dependency {
	return Dependency{Kind: DependencyKindI18N, Key: I18nKeyDependencyKey(key), Revision: revision}
}

type Artifact struct {
	Hash string

	CanonicalPath string

	Manifest Manifest

	Entries map[string][]byte
}

type RedirectDirective struct {
	TargetPath string `json:"targetPath"`

	StatusCode int `json:"statusCode"`
}

type RedirectArtifact struct {
	Hash      string
	Directive RedirectDirective

	Entry []byte
}

func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func artifactPayloadHash(mJSON, html []byte) string {
	payload := make([]byte, 0, len(mJSON)+1+len(html))
	payload = append(payload, mJSON...)
	payload = append(payload, '\n')
	payload = append(payload, html...)
	return SHA256(payload)
}

func EncodeManifest(m *Manifest) ([]byte, error) {
	if m.Dependencies != nil {
		slices.SortStableFunc(m.Dependencies, func(a, b Dependency) int {
			return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Key, b.Key))
		})
	}
	return json.Marshal(m)
}

func NewArtifact(html []byte, m *Manifest) (*Artifact, error) {
	return NewArtifactWithEntries(html, m, nil)
}

func NewArtifactWithEntries(html []byte, m *Manifest, extra map[string][]byte) (*Artifact, error) {
	if m == nil || m.CanonicalPath == "" || m.SourceID == "" {
		return nil, fmt.Errorf("manifest 不完整：必须包含 canonicalPath 与 sourceId")
	}
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	htmlHash := SHA256(html)
	m.Files["index.html"] = htmlHash
	m.HTMLBrotli = IsPrecompressible("index.html", len(html))

	entries := map[string][]byte{
		"index.html":    html,
		"manifest.json": nil,
	}
	for name, data := range extra {
		if name == "" || !filepath.IsLocal(name) || filepath.Clean(name) != name || name == htmlBrotliName || name == "index.html.gz" {
			return nil, fmt.Errorf("伴随文件路径非法: %q", name)
		}
		if _, exists := entries[name]; exists {
			return nil, fmt.Errorf("伴随文件与产物入口重名: %q", name)
		}
		entries[name] = data
		m.Files[name] = SHA256(data)
	}

	mJSON, err := EncodeManifest(m)
	if err != nil {
		return nil, fmt.Errorf("manifest 编码失败: %w", err)
	}
	entries["manifest.json"] = mJSON

	if err = PrecompressEntries(entries); err != nil {
		return nil, err
	}

	hash := artifactPayloadHash(mJSON, html)

	return &Artifact{
		Hash:          hash,
		CanonicalPath: m.CanonicalPath,
		Manifest:      *m,
		Entries:       entries,
	}, nil
}

// NormalizeRedirectTarget 规范化重定向目标：支持站点根路径 "/"、合法 http/https 外链及站内规范路径。
func NormalizeRedirectTarget(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("重定向目标不能为空")
	}
	if trimmed == "/" {
		return "/", nil
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.ParseRequestURI(trimmed)
		if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", fmt.Errorf("非法外部重定向地址 %q", raw)
		}
		return u.String(), nil
	}
	return NormalizeURL(trimmed)
}

func NewRedirectArtifact(targetPath string, statusCode int) (*RedirectArtifact, error) {
	p, err := NormalizeRedirectTarget(targetPath)
	if err != nil {
		return nil, err
	}
	if statusCode != 301 && statusCode != 302 {
		return nil, fmt.Errorf("重定向状态码仅支持 301/302: %d", statusCode)
	}
	entry, err := json.Marshal(RedirectDirective{TargetPath: p, StatusCode: statusCode})
	if err != nil {
		return nil, fmt.Errorf("重定向指令编码失败: %w", err)
	}
	return &RedirectArtifact{
		Hash:      SHA256(entry),
		Directive: RedirectDirective{TargetPath: p, StatusCode: statusCode},
		Entry:     entry,
	}, nil
}

func ParseRedirectEntry(data []byte) (*RedirectDirective, error) {
	var d RedirectDirective
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("重定向指令解析失败: %w", err)
	}
	target, err := NormalizeRedirectTarget(d.TargetPath)
	if err != nil {
		return nil, fmt.Errorf("重定向指令目标非法: %w", err)
	}
	if d.StatusCode != 301 && d.StatusCode != 302 {
		return nil, fmt.Errorf("重定向状态码仅支持 301/302: %d", d.StatusCode)
	}
	d.TargetPath = target
	return &d, nil
}

// ManifestDirForLang 返回发布产物的语言目录。
func ManifestDirForLang(lang string) string { return manifestDir(lang) }
