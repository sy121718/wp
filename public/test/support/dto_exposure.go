package support

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

var defaultCredentialPatterns = []string{
	"password", "passwd", "pwd",
	"secret", "credential", "salt",
	"token", "activationkey", "activation_key",
	"api_key", "apikey", "access_key", "private_key", "secret_key",
}

var defaultDTOExposureAllow = map[string]string{

	"AccountItem.HasPassword":              "布尔开关：只回答「有没有设过密码」，不回显任何凭据值",
	"MyPasswordPageResp.PasswordChanged":   "布尔标记：只回答「本次改密是否已生效」，字段里没有密码或哈希",
	"GoogleSettingsPageResp.HasSecret":     "布尔开关：只回答「Google OAuth 客户端密钥配没配」；密钥 AES-GCM 加密落库，页面不回显任何凭据值",
	"DataForSEOSettingsPageResp.HasSecret": "布尔开关：只回答「DataForSEO 密码配没配」；密码加密落库，页面不回显任何凭据值",
	"PaymentAction.ClientToken":            "公开的一次性卡支付令牌：服务端下发给浏览器、由支付 SDK 换取支付会话，不含商户密钥或用户凭据",
	"GuestAccountResp.PasswordMailed":      "布尔开关：只回答「初始密码有没有寄出去」，字段里没有密码本身",
	"SettingsViewResp.AccessPasswordSet":   "布尔开关：只回答「站点是否设置了访问密码」，字段里没有密码本体",
	"EndpointItem.HasSecret":               "布尔开关：只回答「这个外部集成端点配没配签名密钥」。webhook 的 HMAC 密钥以密文落库、明文只在保存那一刻出现，**没有任何读回接口**（连密文都不出），响应用 HasSecret 而不是回显密钥物 —— 这正是 SEC-009 想要的形状，不是漏网",

	"WarehouseThirdPartyResp.HasCredential":    "布尔开关：只回答「这个仓配没配过对接凭据」（存了密文或引用名），字段里没有凭据本体",
	"WarehouseThirdPartyResp.CredentialMasked": "恒为常量掩码占位（inventoryenums.CredentialMask，****），供表单回显「已配置」；服务端不按用户输入回显任何内容",
	"WarehouseThirdPartyResp.SecretRef":        "凭据的**引用名**（如部署侧的环境变量名）：系统只知道值在别处叫什么、不知道值是什么；名字本身不是秘密，秘密在部署侧",

	"ModelEntry.MaxOutputTokens":   "计量字段：模型声明的最大输出 token 数（整型），不是凭据",
	"ModelRowResp.MaxOutputTokens": "计量字段：模型声明的最大输出 token 数（整型），不是凭据（同 ModelEntry 同名字段）",

	"Provider.HasAPIKey":             "布尔开关：只回答「这个供应商配没配过密钥」。密钥以 AES-GCM 密文落库、无任何读回明文的接口（连密文都不出），响应用 HasAPIKey 而不是回显密钥物",
	"Session.ContextTokens":          "计量字段：上下文窗口已占用的 token 数（整型），不是凭据",
	"SessionItem.Tokens":             "计量字段：会话消息累计 token 数（整型），不是凭据",
	"SessionDetail.VisibleTokens":    "计量字段：当前窗口内可见内容的 token 数（整型），不是凭据",
	"SessionEventItem.ContentTokens": "计量字段：单条事件内容长度的 token 计数（整型），不是凭据",
	"FoldPlanResult.SegmentTokens":   "计量字段：折叠分段各自的 token 数（整型），不是凭据",

	"TokenItem.TokenPrefix": "展示用前缀（令牌前 12 字符），仅用于辨认是哪一把；与落库哈希无关，不能据此反推明文",
	"TokenCreateResp.Token": "刚生成的一次性明文令牌，只在创建应答出现一次（此后无任何读回明文的接口）；不交给创建者就无法使用",

	"McpPageResp.Tokens":         "令牌列表（每项只有前缀、名称、范围、时间与状态，没有任何明文或哈希）；字段名命中词根 \"token\"，值是行列表不是凭据",
	"PreferenceCenterView.Token": "访客偏好中心的签名 URL token：由服务端随退订链接签发，仅用于定位联系人，不是登录/API 凭据；页面随表单回传用于保存偏好",
	"PreferenceSaveForm.Token":   "同上：偏好中心表单回传的签名 URL token，服务端验签后使用，不接受任意伪造值",

	"ChatResult.InputTokens":  "计量字段：上游上报的输入 token 数（整型），不是凭据",
	"ChatResult.OutputTokens": "计量字段：上游上报的输出 token 数（整型），不是凭据",
	"ChatResult.TotalTokens":  "计量字段：上游上报的总 token 数（整型），不是凭据",

	"ChatResult.CachedTokens": "计量字段：上游上报的缓存命中 token 数（整型），不是凭据",

	"EmbeddingResult.InputTokens": "计量字段：embedding 上游上报的输入 token 数（整型），不是凭据",
	"EmbeddingResult.TotalTokens": "计量字段：embedding 上游上报的总 token 数（整型），不是凭据",

	"SessionUsage.Tokens":             "计量字段：这批会话的事件正文 token 累计（整型），不是凭据",
	"SessionUsage.AvgTokens":          "计量字段：单会话平均 token（Tokens/Sessions 的整除结果，整型），不是凭据",
	"SessionUsage.TokensText":         "展示文本：把 Tokens 缩成「12.3M」这类短串，与整数同源、不含凭据",
	"SessionUsage.AvgTokensText":      "展示文本：把 AvgTokens 缩成短串，与整数同源、不含凭据",
	"SessionTokenUsage.ContextTokens": "计量字段：这条会话此刻仍留在上下文里的 token 数（整型），不是凭据",
	"SessionTokenRow.Tokens":          "计量字段：某一类事件贡献的 token 数（整型），不是凭据",
	"SessionModelUsage.Tokens":        "计量字段：某个 (供应商, 模型) 组合消耗的 token 数（整型），不是凭据",
	"SessionModelUsage.TokensText":    "展示文本：把上面的 Tokens 缩成短串（悬浮卡用），与整数同源、不含凭据",

	"SessionCallRow.Tokens":     "计量字段：这一次调用上游上报的总 token 数（整型），不是凭据",
	"SessionCallRow.TokensText": "展示文本：把上面的 Tokens 缩成短串（悬浮卡用），与整数同源、不含凭据",

	"AvailableChannel.ClientToken": "卡组件前端 SDK 初始化用的一次性客户端令牌（如 wintopay_card 经 /v3/merchants/token 实时换取的短效 iframe 挂载令牌），专供结账页浏览器初始化卡输入框，不含商户私钥或 API 凭据",
}

// 识别计量、公开挑战和限定用途的客户端回传值。字段类型、所属包或 JSON 名改变均须重新检查。
func isPublicTokenFact(pkg, key, kind, jsonName string) bool {
	if pkg == "internal/module/cart/dto" {
		// 报价确认回传签名，结账时重校验工程、站点、下单人、价格和有效期。
		return key == "CheckoutQuoteResp.QuoteToken" && kind == "string" && jsonName == "quoteToken"
	}
	if pkg == "internal/module/project/dto" {
		// 绑定域名时，站点管理员必须把这个公开值写到 DNS。
		return key == "SiteDomainResp.VerifyToken" && kind == "string" && jsonName == "verifyToken"
	}
	if pkg != "internal/module/ai/dto" {
		return false
	}
	_, name, _ := strings.Cut(key, ".")
	if name == "" || jsonName != strings.ToLower(name[:1])+name[1:] {
		return false
	}
	switch key {
	case "BrowserJobResp.Token":
		// 浏览器只为已认领的单次任务回传随机值，提交还需校验操作者与页面范围。
		return kind == "string"
	case "SessionContextStatusResp.SystemToolsTokens", "SessionContextStatusResp.ConversationTokens",
		"SessionContextStatusResp.UsedTokens", "SessionContextStatusResp.AvailableTokens", "WorkbenchCompactResp.SavedTokens",
		"SessionTelemetryResp.UncachedTokens", "SessionTelemetryResp.TotalInputTokens", "SessionTelemetryResp.TotalOutputTokens",
		"SessionTelemetryResp.TotalTokens", "SessionTelemetryResp.CachedTokens",
		"WorkbenchExportCallItem.InputTokens", "WorkbenchExportCallItem.OutputTokens", "WorkbenchExportCallItem.TotalTokens", "WorkbenchExportCallItem.CachedTokens":
		return kind == "int64"
	case "SessionTelemetryResp.TokensPerSec":
		return kind == "float64"
	}
	return false
}

type DTOExposureOptions struct {
	Roots []string

	Allow map[string]string

	Patterns []string
}

type DTOExposureFinding struct {
	Key   string
	File  string
	Line  int
	Field string
	Match string
}

func (f DTOExposureFinding) String() string {
	return fmt.Sprintf("%s:%d %s 字段 %q 命中敏感词 %q", f.File, f.Line, f.Key, f.Field, f.Match)
}

func RepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("从 %s 向上未找到 go.mod，无法确定仓库根", dir)
		}
		dir = parent
	}
}

func AssertNoCredentialFieldsInDTOs(t *testing.T, opts DTOExposureOptions) {
	t.Helper()
	findings := ScanDTOExposure(t, opts)
	for _, f := range findings {
		t.Errorf("疑似凭据字段暴露：%s（若确认安全，请在允许清单里写明理由）", f.String())
	}
}

func ScanDTOExposure(t *testing.T, opts DTOExposureOptions) []DTOExposureFinding {
	t.Helper()
	root := RepoRoot(t)
	patterns := opts.Patterns
	if len(patterns) == 0 {
		patterns = defaultCredentialPatterns
	}
	allow := make(map[string]string, len(defaultDTOExposureAllow)+len(opts.Allow))
	for k, v := range defaultDTOExposureAllow {
		allow[k] = v
	}
	for k, v := range opts.Allow {
		allow[k] = v
	}
	roots := opts.Roots
	if len(roots) == 0 {
		roots = []string{"internal"}
	}

	var findings []DTOExposureFinding
	fset := token.NewFileSet()
	for _, rel := range roots {
		dirs, err := findDTODirs(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", rel, err)
		}
		for _, dir := range dirs {
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				t.Fatalf("读取目录 %s 失败: %v", dir, readErr)
			}
			for _, entry := range entries {
				name := entry.Name()
				if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				path := filepath.Join(dir, name)
				file, parseErr := parser.ParseFile(fset, path, nil, parser.ParseComments)
				if parseErr != nil {
					t.Fatalf("解析 %s 失败: %v", path, parseErr)
				}
				relPath, _ := filepath.Rel(root, path)
				findings = append(findings, scanDTOFile(fset, file, relPath, name, patterns, allow)...)
			}
		}
	}

	slices.SortFunc(findings, func(a, b DTOExposureFinding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	return findings
}

func findDTODirs(root string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == "dto" {
			dirs = append(dirs, path)
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(dirs)
	return dirs, nil
}

func scanDTOFile(fset *token.FileSet, file *ast.File, relPath, fileName string, patterns []string, allow map[string]string) []DTOExposureFinding {

	if strings.HasSuffix(fileName, "_req.go") {
		return nil
	}
	var findings []DTOExposureFinding
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok || structType.Fields == nil {
				continue
			}
			if isRequestShape(typeSpec.Name.Name, structType) {
				continue
			}
			for _, field := range structType.Fields.List {
				jsonTag := jsonTagName(field)
				for _, ident := range field.Names {
					fieldName := ident.Name
					if fieldName == "_" {
						continue
					}
					key := typeSpec.Name.Name + "." + fieldName
					if id, ok := field.Type.(*ast.Ident); ok && isPublicTokenFact(filepath.ToSlash(filepath.Dir(relPath)), key, id.Name, jsonTag) {
						continue
					}
					if _, ok := allow[key]; ok {
						continue
					}
					for _, candidate := range []string{fieldName, jsonTag} {
						if candidate == "" {
							continue
						}
						lower := strings.ToLower(candidate)
						for _, bad := range patterns {
							if strings.Contains(lower, strings.ToLower(bad)) {
								findings = append(findings, DTOExposureFinding{
									Key:   key,
									File:  relPath,
									Line:  fset.Position(ident.Pos()).Line,
									Field: candidate,
									Match: bad,
								})
								break
							}
						}
					}
				}
			}
		}
	}
	return findings
}

func isRequestShape(typeName string, structType *ast.StructType) bool {
	if strings.HasSuffix(typeName, "Req") || strings.HasSuffix(typeName, "Request") {
		return true
	}
	for _, field := range structType.Fields.List {
		if field.Tag == nil {
			continue
		}
		tag := field.Tag.Value
		if strings.Contains(tag, "binding:") || strings.Contains(tag, "validate:") {
			return true
		}
	}
	return false
}

func jsonTagName(field *ast.Field) string {
	if field.Tag == nil {
		return ""
	}
	tag := strings.Trim(field.Tag.Value, "`")
	const prefix = `json:"`
	idx := strings.Index(tag, prefix)
	if idx < 0 {
		return ""
	}
	rest := tag[idx+len(prefix):]
	end := strings.Index(rest, "\"")
	if end < 0 {
		return ""
	}
	return strings.Split(rest[:end], ",")[0]
}

func AssertNoCredentialFields(t *testing.T, types ...reflect.Type) {
	t.Helper()
	for _, typ := range types {
		for _, field := range dtoFields(typ) {
			if isPublicTokenFact(field.Pkg, field.Key, field.Kind, field.JSON) {
				continue
			}
			if _, ok := defaultDTOExposureAllow[field.Key]; ok {
				continue
			}
			for _, candidate := range []string{field.Name, field.JSON} {
				if candidate == "" {
					continue
				}
				lower := strings.ToLower(candidate)
				for _, bad := range defaultCredentialPatterns {
					if strings.Contains(lower, bad) {
						t.Errorf("%s 上出现了疑似凭据字段 %q（命中 %q）", typ.Name(), candidate, bad)
					}
				}
			}
		}
	}
}

type dtoField struct {
	Pkg, Key, Kind string
	Name           string
	JSON           string
}

func dtoFields(t reflect.Type) []dtoField {
	return collectFields(t, nil, map[reflect.Type]bool{})
}

func collectFields(t reflect.Type, acc []dtoField, seen map[reflect.Type]bool) []dtoField {
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return acc
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		jsonName, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		acc = append(acc, dtoField{Pkg: strings.TrimPrefix(t.PkgPath(), "go_wp/"), Key: t.Name() + "." + f.Name, Kind: f.Type.String(), Name: f.Name, JSON: jsonName})
		switch f.Type.Kind() {
		case reflect.Struct, reflect.Ptr, reflect.Slice, reflect.Array:
			acc = collectFields(f.Type, acc, seen)
		}
	}
	return acc
}
