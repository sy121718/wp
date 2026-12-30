package i18n

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"

	json "go_wp/pkg/jsonx"
)

// 词条默认源的语言常量。资源文件在 public/lang，类型与解析住在本包。
const (
	LangZhCN = "zh-CN"
	LangEnUS = "en-US"
)

// 词条范围：只用于后台筛选，不参与站点重建判定（见 docs/i18n-l10n-upgrade.md §2）。
const (
	ScopeResponse = "response"
	ScopeEnum     = "enum"
	ScopeAdminUI  = "admin_ui"
	ScopeSiteUI   = "site_ui"
)

// SeedEntry 是一条出厂词条。status 不在种子内：启禁用是运营状态，同步时保留原值。
type SeedEntry struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Scope    string `json:"scope"`
	HTTPCode int    `json:"httpCode"`
	Category string `json:"category"`
	Remark   string `json:"remark"`
}

// SeedFile 是一个模块在一个语言下的完整出厂词库。
type SeedFile struct {
	Module  string      `json:"module"`
	Lang    string      `json:"lang"`
	Entries []SeedEntry `json:"entries"`
}

// Seed 是全部内嵌种子的只读视图。
//
// 类型与解析归本包而不是 public/lang：依赖方向是 public -> pkg，
// pkg 不得 import public（public/test/architecture/pkg_dependency_test.go）。
// 资源仍只有一份（public/lang/{zh-CN,en-US}/<module>.json），
// 由 public/lang 的 go:embed 交给本包解析，组合根用 SetSeed 注入。
type Seed struct {
	// Files 按「语言/模块」升序排列。
	Files []SeedFile
	// byLang[lang][key] 是唯一条目；重复 key 在解析期即报错。
	byLang map[string]map[string]*SeedEntry
	digest string
}

var (
	seedMu       sync.RWMutex
	injectedSeed *Seed
)

// ErrSeedNotLoaded 表示组合根没有注入出厂词库。
var ErrSeedNotLoaded = errors.New("出厂词库未注入：组合根需先调用 i18n.SetSeed")

// SetSeed 注入出厂种子。注入点只有组合根（cmd / internal/routers）与测试夹具，
// pkg 内部不自行读取资源目录（AGENTS.md 不变量 8）。
func SetSeed(s *Seed) {
	seedMu.Lock()
	injectedSeed = s
	seedMu.Unlock()
}

// CurrentSeed 返回已注入的出厂种子；未注入时返回 nil。
func CurrentSeed() *Seed {
	seedMu.RLock()
	defer seedMu.RUnlock()
	return injectedSeed
}

func requireSeed() (*Seed, error) {
	if s := CurrentSeed(); s != nil {
		return s, nil
	}
	return nil, ErrSeedNotLoaded
}

// seedDigestNewline 是摘要计算里的分隔字节。
const seedDigestNewline = byte(10)

// SeedDigest 计算 fsys 下 zh-CN/en-US 的 *.json 的「路径 + 内容」摘要，与 public/schema 同构。
func SeedDigest(fsys fs.FS) (string, error) {
	names, err := seedFileNames(fsys)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, name := range names {
		data, readErr := fs.ReadFile(fsys, name)
		if readErr != nil {
			return "", fmt.Errorf("读取词库 %s 失败: %w", name, readErr)
		}
		fmt.Fprintf(h, "%d:%s", len(name), name)
		h.Write([]byte{seedDigestNewline})
		h.Write(data)
		h.Write([]byte{seedDigestNewline})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// LoadSeed 解析并校验 fsys 下的出厂词库。返回的 *Seed 是只读值，调用方不得修改。
func LoadSeed(fsys fs.FS) (*Seed, error) {
	names, err := seedFileNames(fsys)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("词库目录里没有任何 JSON")
	}
	digest, err := SeedDigest(fsys)
	if err != nil {
		return nil, err
	}
	seed := &Seed{
		Files:  make([]SeedFile, 0, len(names)),
		byLang: make(map[string]map[string]*SeedEntry, 2),
		digest: digest,
	}
	// 同一备注、分类和范围会出现在许多条目中，去重表只在本轮装载时存活。
	metadata := make(map[string]string)
	share := func(v string) string {
		if prev, ok := metadata[v]; ok {
			return prev
		}
		metadata[v] = v
		return v
	}
	for _, name := range names {
		data, readErr := fs.ReadFile(fsys, name)
		if readErr != nil {
			return nil, fmt.Errorf("读取词库 %s 失败: %w", name, readErr)
		}
		var f SeedFile
		if unmarshalErr := json.Unmarshal(data, &f); unmarshalErr != nil {
			return nil, fmt.Errorf("解析词库 %s 失败: %w", name, unmarshalErr)
		}
		if validateErr := validateSeedFile(name, &f); validateErr != nil {
			return nil, validateErr
		}
		if seed.byLang[f.Lang] == nil {
			seed.byLang[f.Lang] = make(map[string]*SeedEntry, len(f.Entries))
		}
		// 索引直接指向只读分片中的条目，不再复制一整份结构体。
		for i := range f.Entries {
			e := &f.Entries[i]
			e.Scope = share(e.Scope)
			e.Category = share(e.Category)
			e.Remark = share(e.Remark)
			if prev, dup := seed.byLang[f.Lang][e.Key]; dup {
				return nil, fmt.Errorf("词库 %s：key %q 重复（已存在于模块 %s）", name, e.Key, prev.Remark)
			}
			seed.byLang[f.Lang][e.Key] = e
		}
		seed.Files = append(seed.Files, f)
	}
	return seed, nil
}

func seedFileNames(fsys fs.FS) ([]string, error) {
	var out []string
	for _, langCode := range []string{LangZhCN, LangEnUS} {
		entries, err := fs.ReadDir(fsys, langCode)
		if err != nil {
			return nil, fmt.Errorf("词库目录 %s 缺失: %w", langCode, err)
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				out = append(out, langCode+"/"+e.Name())
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// DigestOf 返回这份种子对应的摘要。
func (s *Seed) DigestOf() string {
	if s == nil {
		return ""
	}
	return s.digest
}

// Langs 返回种子覆盖的语言，按字母序。
func (s *Seed) Langs() []string {
	if s == nil {
		return nil
	}
	out := make([]string, 0, len(s.byLang))
	for l := range s.byLang {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// Entries 返回某语言的全部条目，按 key 升序。
func (s *Seed) Entries(langCode string) []SeedEntry {
	if s == nil {
		return nil
	}
	m := s.byLang[strings.TrimSpace(langCode)]
	out := make([]SeedEntry, 0, len(m))
	for _, e := range m {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// Lookup 按 (lang, key) 取出厂词条；恢复默认与「无出厂值」判定都走这里。
func (s *Seed) Lookup(langCode, key string) (SeedEntry, bool) {
	if s == nil {
		return SeedEntry{}, false
	}
	e, ok := s.byLang[strings.TrimSpace(langCode)][strings.TrimSpace(key)]
	if !ok {
		return SeedEntry{}, false
	}
	return *e, true
}

// Modules 返回种子覆盖的模块分组，按字母序。分组名与 modulekit.Manifest.I18nShards 对齐。
func (s *Seed) Modules() []string {
	if s == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(s.Files))
	for _, f := range s.Files {
		seen[f.Module] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func validateSeedFile(name string, f *SeedFile) error {
	want := strings.SplitN(name, "/", 2)[0]
	if f.Lang != want {
		return fmt.Errorf("词库 %s：lang 字段 %q 与目录 %q 不一致", name, f.Lang, want)
	}
	if f.Module == "" {
		return fmt.Errorf("词库 %s：module 字段为空", name)
	}
	if len(f.Entries) == 0 {
		return fmt.Errorf("词库 %s：entries 为空", name)
	}
	prevKey := ""
	for i, e := range f.Entries {
		if !ValidKey(e.Key) {
			return fmt.Errorf("词库 %s：key %q 不合法（1-15 位 ASCII，首字符字母）", name, e.Key)
		}
		if i > 0 && e.Key <= prevKey {
			return fmt.Errorf("词库 %s：key %q 未按升序排列（前一条 %q）", name, e.Key, prevKey)
		}
		prevKey = e.Key
		if strings.TrimSpace(e.Value) == "" {
			return fmt.Errorf("词库 %s：key %q 的 value 为空", name, e.Key)
		}
		if !ValidScope(e.Scope) {
			return fmt.Errorf("词库 %s：key %q 的 scope %q 不在 %s/%s/%s/%s 内", name, e.Key, e.Scope, ScopeResponse, ScopeEnum, ScopeAdminUI, ScopeSiteUI)
		}
	}
	return nil
}

// ValidKey 判定词条 key 形态：1-15 位 ASCII 字母数字、首字符字母。
func ValidKey(key string) bool {
	if len(key) == 0 || len(key) > 15 {
		return false
	}
	for i, r := range key {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// ValidScope 判定 scope 取值。
func ValidScope(scope string) bool {
	switch scope {
	case ScopeResponse, ScopeEnum, ScopeAdminUI, ScopeSiteUI:
		return true
	default:
		return false
	}
}

// ClassifyScope 是 scope 归类的唯一实现：生成种子与升级回填共用。
func ClassifyScope(key, category, remark string) string {
	key = strings.TrimSpace(key)
	category = strings.TrimSpace(category)
	remark = strings.TrimSpace(remark)
	switch {
	case strings.HasPrefix(key, "Err"), strings.HasPrefix(key, "sysErr"),
		strings.HasPrefix(key, "Msg"), strings.HasPrefix(key, "Detail"):
		return ScopeResponse
	case category == "error", category == "msg", category == "text":
		return ScopeResponse
	case category == "enum", strings.Contains(remark, "enums"):
		return ScopeEnum
	case category == "site", hasAnyPrefix(remark, "components", "pkg/builder", "site"):
		return ScopeSiteUI
	default:
		return ScopeAdminUI
	}
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
