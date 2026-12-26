package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

// mediaGateSource 是本门禁自身在报告白名单过期时使用的路径。
const mediaGateSource = "public/test/architecture/media_single_source_gate_test.go"

// mediaScanExts 是参与扫描的源码与模板扩展名。
var mediaScanExts = map[string]bool{
	".go": true, ".ts": true, ".js": true, ".cjs": true, ".mjs": true,
	".html": true, ".jet": true, ".py": true, ".sql": true, ".json": true,
}

// mediaSkipDirs 是不扫描的目录：按目录名（任意层级）或相对路径命中。
var mediaSkipDirs = map[string]bool{
	".git":                true,
	".claude":             true,
	"node_modules":        true,
	"testdata":            true,
	"workbench-contracts": true,
	"tmp":                 true, // 本地调试脚本/air 产物（.gitignore 的 /tmp/，不入库，不是产品代码）
	// 生成物目录：源码已判，扫产物只会让同一处违规报两遍。
	"internal/templates/static/js/editor-app": true, // 编辑器 bundle 与转译产物
	"pkg/view/ui/assets/js":                   true, // UI 资产 js 产物
	"pkg/builder/editor/assets/js":            true, // .ts 转译 overlay
}

// mediaSkipFilePatterns 是不判的文件：测试夹具与压缩/声明产物。
var mediaSkipFilePatterns = []*regexp.Regexp{
	regexp.MustCompile(`\.min\.js$`),
	regexp.MustCompile(`\.gz$`),
	regexp.MustCompile(`\.d\.ts$`),
	regexp.MustCompile(`_test\.go$`),
	regexp.MustCompile(`\.test\.(c|m)?(j|t)s$`),
}

// mediaWhitelistEntry 是一条白名单：路径正则 + 理由。
type mediaWhitelistEntry struct {
	pattern    *regexp.Regexp
	patternSrc string
	reason     string
}

func mediaAllow(pattern, reason string) mediaWhitelistEntry {
	return mediaWhitelistEntry{
		pattern:    regexp.MustCompile(pattern),
		patternSrc: pattern,
		reason:     reason,
	}
}

// mediaWhitelist 是媒体单一入口的文件级豁免清单；加条目必须写理由。
var mediaWhitelist = []mediaWhitelistEntry{
	mediaAllow(`^internal/module/media/`, "媒体模块本身：唯一的上传/替换/删除端点实现"),
	mediaAllow(`^internal/templates/admin/media/media\.html$`, "媒体库页：仅用于 canAccess 权限可见性判断，非上传实现"),
	mediaAllow(`^internal/templates/admin/media/media_upload\.html$`, "媒体库页：上传队列唯一业务宿主"),
	mediaAllow(`^internal/templates/src/js/editor-app/methods/media\.ts$`, "编辑器内嵌媒体库：唯一的选图/上传实现"),
	mediaAllow(`^pkg/view/ui/src/js/ui/mediafield\.ts$`, "后台通用媒体选择弹窗：唯一选图控件内嵌就地上传，调用 /api/media/upload 统一入口"),
	mediaAllow(`^internal/templates/src/js/editor-app/host\.ts$`, "宿主装配：声明 uploadURL 常量，由 methods/media.ts 使用"),
	mediaAllow(`^internal/templates/workbench/layout\.html$`, "媒体库面板的隐藏 file 输入（单处，由 methods/media.ts 驱动）"),
	mediaAllow(`^internal/templates/admin/partials/ai_fab\.html$`, "聊天会话的临时附件，不是媒体资源：图片在前端读成 data URI 随提问直发模型，不产生可复用的媒体 id 或存储地址，按设计不入库（用户在 2026-11-27 明确这条边界）"),
	mediaAllow(`^internal/templates/admin/dashboard\.html$`, "概览页内联的同一个 AI 悬浮层宿主：同一份聊天临时附件，按设计不入库"),
	mediaAllow(`^internal/templates/src/js/ui/ai-fab\.ts$`, "聊天临时附件的 data URI 读取实现（配 FileReader，不落库）：附件只存在于对话上下文，按设计不入库"),
	mediaAllow(`^public/schema/tables/sys_(resource|casbin_rule)\.sql$`, "资源与策略种子登记上传路由及授权"),
	mediaAllow(`^scripts/wp-import/`, "WordPress 迁移 CLI：运维工具，直接灌媒体库"),
	mediaAllow(`^scripts/tests/`, "门禁脚本自己的测试夹具"),
	mediaAllow(`^internal/templates/static/js/ui/write-contracts\.json$`, "路由契约生成物：由 Go 路由反射生成，非实现"),
	mediaAllow(`^pkg/web/binding\.go$`, "请求绑定底座：只把 multipart 文件头回填进 DTO 字段，不落库、不写存储；文件的入库/校验/去重仍只在 media 模块唯一端点"),
}

var (
	mediaQueueCallRe  = regexp.MustCompile(`\{\{\s*(?:yield\s+)?uploadQueue\s*\([^}]*\)`)
	mediaQueueInputRe = regexp.MustCompile(`<input\s+[^>]*?\btype="file"[^>]*?\bdata-uq-input\b[^>]*>`)
	mediaDemoCallRe   = regexp.MustCompile(`\baction\s*=\s*"/showcase/mock-upload"`)
	mediaFileInputRe  = regexp.MustCompile(`type\s*=\s*['"]file['"]`)
	mediaUploadLitRe  = regexp.MustCompile(`/api/media/upload`)
	mediaGoFormFileRe = regexp.MustCompile(`\.FormFile\(`)
	mediaGoFileHeadRe = regexp.MustCompile(`multipart\.FileHeader`)
)

// mediaBandRule 是反向护栏：路径命中后该文件仍不得出现指定形态（防回退）。
type mediaBandRule struct {
	path      *regexp.Regexp
	forbidden *regexp.Regexp
	reason    string
}

var mediaBands = []mediaBandRule{
	{
		path:      regexp.MustCompile(`^pkg/builder/editor/src/js/editor/methods/controls/text\.ts$`),
		forbidden: regexp.MustCompile(`FormData|XMLHttpRequest|/api/media/upload`),
		reason:    "富文本附件必须走媒体库：本文件不得自建上传请求",
	},
	{
		path:      regexp.MustCompile(`^internal/module/ai/(?:dto/ai_workbench_resources_req|inbound/http/ai_workbench_resources_handle|service/ai_workbench_files)\.go$`),
		forbidden: regexp.MustCompile(`\b(?:os\.(?:Create|CreateTemp|OpenFile|WriteFile)|ioutil\.(?:WriteFile|TempFile)|\w+\.(?:SaveUploadedFile|Upload|PutObject|Save|SaveAs|WriteFile))\s*\(`),
		reason:    "工作台文档导入仅限量读取并提取文本，不得落盘或上传",
	},
}

// mediaViolation 是一条门禁违规。
type mediaViolation struct {
	Path   string
	Line   int
	Text   string
	Reason string
}

// mediaScanReport 是一次扫描的汇总。
type mediaScanReport struct {
	Scanned       int
	WhitelistHits []int
	Violations    []mediaViolation
}

// stripMediaComments 按语言剥离注释，口径与旧 shell 门禁一致。
func stripMediaComments(src, ext string) string {
	switch ext {
	case ".ts", ".js", ".cjs", ".mjs", ".go", ".json":
		src = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(src, "")
		return regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(src, "")
	case ".html", ".jet":
		src = regexp.MustCompile(`(?s)\{\*.*?\*\}`).ReplaceAllString(src, "")
		return regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(src, "")
	case ".py":
		return regexp.MustCompile(`(?m)^\s*#.*$`).ReplaceAllString(src, "")
	case ".sql":
		return regexp.MustCompile(`(?m)^\s*--.*$`).ReplaceAllString(src, "")
	default:
		return src
	}
}

func mediaRegexHits(src string, rx *regexp.Regexp) []mediaViolation {
	var out []mediaViolation
	for _, loc := range rx.FindAllStringIndex(src, -1) {
		line := strings.Count(src[:loc[0]], "\n") + 1
		out = append(out, mediaViolation{Line: line, Text: src[loc[0]:loc[1]]})
	}
	return out
}

const workbenchImportDTO = "internal/module/ai/dto/ai_workbench_resources_req.go"

// 工作台导入只读取一份临时文档。仅忽略已审计的字段类型，保留同行及其余源码检查。
func maskWorkbenchImportHeader(src string) string {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, workbenchImportDTO, src, parser.SkipObjectResolution)
	if err != nil || file.Name.Name != "aidto" {
		return src
	}
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			continue
		}
		for _, spec := range group.Specs {
			typ := spec.(*ast.TypeSpec)
			st, ok := typ.Type.(*ast.StructType)
			if !ok || typ.Name.Name != "WorkbenchFileImportReq" || len(st.Fields.List) != 1 {
				continue
			}
			field := st.Fields.List[0]
			if len(field.Names) != 1 || field.Names[0].Name != "Files" || field.Tag == nil ||
				field.Tag.Value != "`form:\"file\" binding:\"required,len=1\"`" {
				continue
			}
			start, end := fset.PositionFor(field.Type.Pos(), false).Offset, fset.PositionFor(field.Type.End(), false).Offset
			if src[start:end] == "[]*multipart.FileHeader" {
				return src[:start] + src[end:]
			}
		}
	}
	return src
}

// evaluateMediaSource 判定单个文件：返回违规与命中的白名单下标（未命中为 -1）。
func evaluateMediaSource(relPath, ext, raw string, whitelist []mediaWhitelistEntry, bands []mediaBandRule) ([]mediaViolation, int) {
	if relPath == workbenchImportDTO {
		raw = maskWorkbenchImportHeader(raw)
	}
	src := stripMediaComments(raw, ext)

	whitelistHit := -1
	for i, entry := range whitelist {
		if entry.pattern.MatchString(relPath) {
			whitelistHit = i
			break
		}
	}

	var violations []mediaViolation
	// 公共队列拥有原生选择器。使用者仍按入口检查，防止间接绕过文件输入限制。
	if (ext == ".html" || ext == ".jet") && strings.Contains(src, "uploadQueue") {
		for _, hit := range mediaRegexHits(src, mediaQueueCallRe) {
			if relPath == "internal/templates/admin/media/media_upload.html" ||
				(relPath == "cmd/ui-showcase/templates/demos/scenario_iv_upload_queue.jet" && mediaDemoCallRe.MatchString(hit.Text)) {
				continue
			}
			hit.Path = relPath
			hit.Reason = "上传队列只允许媒体上传页与离线模拟示例调用"
			violations = append(violations, hit)
		}
	}
	if whitelistHit < 0 {
		type check struct {
			rx     *regexp.Regexp
			reason string
		}
		var checks []check
		switch ext {
		case ".html", ".jet", ".js", ".ts", ".cjs", ".mjs":
			if relPath == "pkg/view/ui/templates/ui/upload_queue.jet" {
				// 只认队列绑定的单个原生输入，额外输入和真实上传地址仍报错。
				if len(mediaQueueInputRe.FindAllStringIndex(src, 2)) == 1 && len(mediaFileInputRe.FindAllStringIndex(src, 2)) == 1 {
					break
				}
			}
			checks = append(checks, check{
				rx:     mediaFileInputRe,
				reason: `存在 type="file" 文件输入 —— 选文件必须走媒体库（openMediaPicker / 媒体库页）`,
			})
		}
		checks = append(checks, check{
			rx:     mediaUploadLitRe,
			reason: "直接引用了上传端点 /api/media/upload —— 上传只由媒体库实现",
		})
		if ext == ".go" {
			checks = append(checks,
				check{rx: mediaGoFormFileRe, reason: "自行读取 multipart 文件（.FormFile）—— 文件入库只在 internal/module/media"},
				check{rx: mediaGoFileHeadRe, reason: "出现 multipart.FileHeader —— 文件入库只在 internal/module/media"},
			)
		}
		for _, c := range checks {
			for _, hit := range mediaRegexHits(src, c.rx) {
				hit.Path = relPath
				hit.Reason = c.reason
				violations = append(violations, hit)
			}
		}
	}

	for _, band := range bands {
		if !band.path.MatchString(relPath) {
			continue
		}
		for _, hit := range mediaRegexHits(src, band.forbidden) {
			hit.Path = relPath
			hit.Reason = band.reason
			violations = append(violations, hit)
		}
	}
	return violations, whitelistHit
}

// checkMediaSingleSource 扫描仓库并返回汇总；白名单无匹配条目也作为违规报告。
func checkMediaSingleSource(root string, whitelist []mediaWhitelistEntry, bands []mediaBandRule) (mediaScanReport, error) {
	report := mediaScanReport{WhitelistHits: make([]int, len(whitelist))}

	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			rel = ""
		}
		if d.IsDir() {
			if rel != "" && mediaSkipDirs[rel] {
				return filepath.SkipDir
			}
			if mediaSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(d.Name())
		if ext == "" || !mediaScanExts[ext] {
			return nil
		}
		for _, p := range mediaSkipFilePatterns {
			if p.MatchString(d.Name()) {
				return nil
			}
		}

		report.Scanned++
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if !utf8.Valid(data) {
			return nil
		}
		violations, hit := evaluateMediaSource(rel, ext, string(data), whitelist, bands)
		if hit >= 0 {
			report.WhitelistHits[hit]++
		}
		report.Violations = append(report.Violations, violations...)
		return nil
	})
	if walkErr != nil {
		return report, walkErr
	}

	for i, entry := range whitelist {
		if report.WhitelistHits[i] == 0 {
			report.Violations = append(report.Violations, mediaViolation{
				Path:   mediaGateSource,
				Line:   0,
				Text:   entry.patternSrc,
				Reason: "白名单条目的路径没有任何文件匹配 —— 拼错会静默放行，修掉或删掉它",
			})
		}
	}
	sort.SliceStable(report.Violations, func(i, j int) bool {
		a, b := report.Violations[i], report.Violations[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return report, nil
}

func formatMediaViolations(violations []mediaViolation) string {
	var b strings.Builder
	for _, v := range violations {
		fmt.Fprintf(&b, "  ✗ %s:%d：%s（命中 %s）\n", v.Path, v.Line, v.Reason, v.Text)
	}
	return b.String()
}

func TestMediaSingleSourceGate(t *testing.T) {
	root := repoRoot(t)
	report, err := checkMediaSingleSource(root, mediaWhitelist, mediaBands)
	if err != nil {
		t.Fatalf("扫描失败：%v", err)
	}
	if len(report.Violations) > 0 {
		t.Fatalf("媒体单一入口门禁失败（扫描 %d 个文件，白名单 %d 条）：\n%s\n"+
			"媒体上传入口见 internal/templates/admin/media/media_upload.html。",
			report.Scanned, len(mediaWhitelist), formatMediaViolations(report.Violations))
	}
	t.Logf("✓ 媒体单一入口（扫描 %d 个文件，白名单 %d 条）", report.Scanned, len(mediaWhitelist))
}

func TestMediaSingleSourceDetectsFileInput(t *testing.T) {
	for _, ext := range []string{".html", ".jet", ".js", ".ts", ".cjs", ".mjs"} {
		raw := `<input type = "file" name="x">`
		violations, _ := evaluateMediaSource("web/page"+ext, ext, raw, nil, nil)
		if len(violations) != 1 || violations[0].Line != 1 {
			t.Errorf("%s 的 type=\"file\" 未被识别（或行号错误）：%+v", ext, violations)
		}
	}
	for _, ext := range []string{".go", ".py", ".sql", ".json"} {
		raw := `const x = 'type="file"'`
		violations, _ := evaluateMediaSource("other"+ext, ext, raw, nil, nil)
		for _, v := range violations {
			if strings.Contains(v.Reason, `type="file"`) {
				t.Errorf("%s 不应按前端文件输入判据命中：%+v", ext, v)
			}
		}
	}
	violations, _ := evaluateMediaSource("web/page.ts", ".ts", "a\ntype='file'", nil, nil)
	if len(violations) != 1 || violations[0].Line != 2 {
		t.Errorf("单引号与第二行行号应被识别：%+v", violations)
	}
}

func TestMediaSingleSourceDetectsUploadEndpointLiteral(t *testing.T) {
	for _, ext := range []string{".go", ".ts", ".js", ".html", ".jet", ".py", ".sql", ".json"} {
		raw := "a\nfetch('/api/media/upload')"
		violations, _ := evaluateMediaSource("web/page"+ext, ext, raw, nil, nil)
		if len(violations) != 1 || violations[0].Line != 2 || violations[0].Text != "/api/media/upload" {
			t.Errorf("%s 的端点字面量未被识别：%+v", ext, violations)
		}
	}
}

func TestMediaSingleSourceDetectsGoMultipartReads(t *testing.T) {
	raw := "func h() {\n\tf, _ := r.FormFile(\"f\")\n\tvar fh *multipart.FileHeader\n}\n"
	violations, _ := evaluateMediaSource("internal/web/h.go", ".go", raw, nil, nil)
	if len(violations) != 2 {
		t.Fatalf("Go multipart 文件读取应命中 2 处：%+v", violations)
	}
	if violations[0].Line != 2 || violations[1].Line != 3 {
		t.Errorf("Go 命中行号错误：%+v", violations)
	}
	if !strings.Contains(violations[0].Reason, ".FormFile") || !strings.Contains(violations[1].Reason, "multipart.FileHeader") {
		t.Errorf("Go 命中理由错误：%+v", violations)
	}

	violations, _ = evaluateMediaSource("web/x.ts", ".ts", raw, nil, nil)
	for _, v := range violations {
		if strings.Contains(v.Reason, ".FormFile") || strings.Contains(v.Reason, "multipart.FileHeader") {
			t.Errorf("非 Go 文件不应按 Go 判据命中：%+v", v)
		}
	}
}

func TestMediaSingleSourceReverseBandForbidsRichTextUpload(t *testing.T) {
	path := "pkg/builder/editor/src/js/editor/methods/controls/text.ts"
	cases := []string{
		"const fd = new FormData();",
		"const xhr = new XMLHttpRequest();",
		"fetch('/api/media/upload');",
	}
	for _, raw := range cases {
		violations, _ := evaluateMediaSource(path, ".ts", raw, nil, mediaBands)
		bandHit := false
		for _, v := range violations {
			if v.Reason == mediaBands[0].reason {
				bandHit = true
			}
		}
		if !bandHit {
			t.Errorf("反向护栏未拦住 %q：%+v", raw, violations)
		}
	}
	// 反向护栏不受白名单豁免。
	waived := []mediaWhitelistEntry{mediaAllow(`^pkg/builder/editor/`, "测试豁免")}
	violations, hit := evaluateMediaSource(path, ".ts", "const fd = new FormData();", waived, mediaBands)
	if hit != 0 || len(violations) != 1 {
		t.Errorf("反向护栏在白名单下仍应生效：hit=%d violations=%+v", hit, violations)
	}
	// 其它文件不触发该护栏。
	violations, _ = evaluateMediaSource("pkg/builder/editor/src/js/editor/methods/controls/other.ts", ".ts", "const fd = new FormData();", nil, mediaBands)
	if len(violations) != 0 {
		t.Errorf("反向护栏只应约束 controls/text.ts：%+v", violations)
	}
}

func TestMediaSingleSourceStripsCommentsBeforeMatching(t *testing.T) {
	cases := []struct {
		ext      string
		raw      string
		wantNone bool
	}{
		{".ts", "// /api/media/upload\n/* type=\"file\" */\nconst ok = 1", true},
		{".js", "// /api/media/upload\n/* .FormFile( */", true},
		{".go", "// .FormFile(\n/* multipart.FileHeader /api/media/upload */\npackage x", true},
		{".json", "// /api/media/upload\n{\"a\":1}", true},
		{".html", "{* <input type=\"file\"> *}\n<!-- /api/media/upload -->\n<div></div>", true},
		{".jet", "{* type=\"file\" *}\n<!-- /api/media/upload -->\n<div></div>", true},
		{".py", "# /api/media/upload\nprint(1)", true},
		{".sql", "-- /api/media/upload\nSELECT 1;", true},
		// 注释剥离后真实代码仍须命中，不能漏代码。
		{".ts", "// comment\nconst u = '/api/media/upload';", false},
		{".go", "/* comment */\n_, _ = r.FormFile(\"f\")", false},
		{".html", "<!-- comment -->\n<input type=\"file\">", false},
		{".py", "x = '/api/media/upload'  # trailing", false},
		{".sql", "/* nothing */\nSELECT '/api/media/upload';", false},
	}
	for _, tc := range cases {
		violations, _ := evaluateMediaSource("web/file"+tc.ext, tc.ext, tc.raw, nil, nil)
		if tc.wantNone && len(violations) != 0 {
			t.Errorf("%s 注释内容被误报：%+v", tc.ext, violations)
		}
		if !tc.wantNone && len(violations) == 0 {
			t.Errorf("%s 注释剥离后真实代码未命中：%q", tc.ext, tc.raw)
		}
	}
}

func TestMediaSingleSourceWhitelistWaivesFileButStillCounts(t *testing.T) {
	root := t.TempDir()
	mediaDir := filepath.Join(root, "internal", "module", "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "package media\nfunc f() { r.FormFile(\"f\"); var h *multipart.FileHeader }\n"
	if err := os.WriteFile(filepath.Join(mediaDir, "upload.go"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	otherDir := filepath.Join(root, "internal", "web")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "handler.go"), []byte("package web\nconst u = \"/api/media/upload\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	whitelist := []mediaWhitelistEntry{mediaAllow(`^internal/module/media/`, "测试理由")}
	report, err := checkMediaSingleSource(root, whitelist, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Scanned != 2 {
		t.Errorf("白名单命中的文件仍应计入扫描数：got %d want 2", report.Scanned)
	}
	if report.WhitelistHits[0] != 1 {
		t.Errorf("白名单命中次数错误：%v", report.WhitelistHits)
	}
	if len(report.Violations) != 1 || report.Violations[0].Path != "internal/web/handler.go" {
		t.Errorf("白名单豁免后应只剩另一文件的违规：%+v", report.Violations)
	}
}

func TestMediaSingleSourceReportsStaleWhitelistEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ok.ts"), []byte("const a = 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	whitelist := []mediaWhitelistEntry{
		mediaAllow(`^no/such/path/`, "过期条目"),
	}
	report, err := checkMediaSingleSource(root, whitelist, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Violations) != 1 {
		t.Fatalf("白名单无匹配时应报 1 条违规：%+v", report.Violations)
	}
	v := report.Violations[0]
	if v.Path != mediaGateSource || v.Line != 0 || v.Text != `^no/such/path/` || !strings.Contains(v.Reason, "白名单") {
		t.Errorf("白名单过期违规内容错误：%+v", v)
	}
}

func TestMediaSingleSourceScanSkipsGeneratedDirsAndTestFiles(t *testing.T) {
	root := t.TempDir()
	write := func(rel, raw string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bad := `<input type="file"> /api/media/upload`

	// 应扫描并违规的源码。
	write("src/page.ts", bad)
	write("src/ok.py", "print(1)\n")
	// 应跳过的目录（生成物 / 依赖 / 夹具 / 临时目录）。
	for _, dir := range []string{
		"node_modules/pkg",
		"testdata",
		"workbench-contracts",
		"tmp",
		".git",
		".claude",
		"internal/templates/static/js/editor-app/methods",
		"pkg/view/ui/assets/js",
		"pkg/builder/editor/assets/js",
		"nested/node_modules/pkg",
	} {
		write(dir+"/bad.ts", bad)
	}
	// 应跳过的文件（测试夹具与产物）。
	for _, name := range []string{
		"src/page_test.go",
		"src/foo.test.ts",
		"src/foo.test.mjs",
		"src/foo.spec.tsx",
		"src/app.min.js",
		"src/app.d.ts",
	} {
		write(name, "package x\nfunc f(){ r.FormFile(\"f\") }\n"+bad)
	}
	// 扩展名不在扫描范围。
	write("src/readme.txt", bad)
	write("src/style.css", bad)

	report, err := checkMediaSingleSource(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Scanned != 2 {
		t.Errorf("扫描文件数应为 2（src/page.ts 与 src/ok.py）：got %d", report.Scanned)
	}
	if len(report.Violations) == 0 {
		t.Fatal("应扫描的 src/page.ts 违规未报告")
	}
	seen := map[string]bool{}
	for _, v := range report.Violations {
		seen[v.Path] = true
	}
	if seen["src/ok.py"] {
		t.Errorf("正常文件不应报违规")
	}
	for _, v := range report.Violations {
		if v.Path != "src/page.ts" {
			t.Errorf("被跳过的路径不应出现在违规中：%s", v.Path)
		}
	}
}

func TestMediaUploadQueueOwnership(t *testing.T) {
	const demo = "cmd/ui-showcase/templates/demos/scenario_iv_upload_queue.jet"
	const queue = "pkg/view/ui/templates/ui/upload_queue.jet"
	for _, tc := range []struct {
		file, src string
		deny      bool
	}{
		{queue, `<input type="file" data-uq-input>`, false},
		{queue, `<input type="file" data-uq-input><input type="file">`, true},
		{queue, `<input type="file">`, true},
		{queue, `/api/media/upload`, true},
		{demo, `{{yield uploadQueue(id="demo", action="/showcase/mock-upload")}}`, false},
		{demo, `{{yield uploadQueue(id="demo", action="/other")}}`, true},
		{"internal/templates/admin/other/index.html", `{{yield uploadQueue(id="x", action=path)}}`, true},
	} {
		got, _ := evaluateMediaSource(tc.file, filepath.Ext(tc.file), tc.src, mediaWhitelist, mediaBands)
		if (len(got) > 0) != tc.deny {
			t.Errorf("%s %s: %v", tc.file, tc.src, got)
		}
	}
}

func TestMediaSingleSourceWorkbenchImportOnly(t *testing.T) {
	const dto = "package aidto\nimport \"mime/multipart\"\ntype WorkbenchFileImportReq struct { Files []*multipart.FileHeader `form:\"file\" binding:\"required,len=1\"` }\n"
	for _, tc := range []struct {
		path, src string
		want      int
	}{
		{workbenchImportDTO, dto, 0},
		{"internal/module/ai/dto/other.go", dto, 1},
		{workbenchImportDTO, strings.Replace(dto, "Files", "Other", 1), 1},
		{workbenchImportDTO, strings.Replace(dto, "len=1", "len=2", 1), 1},
		{workbenchImportDTO, dto + "var other *multipart.FileHeader", 1},
		{workbenchImportDTO, dto + "func f(){ r.FormFile(\"file\"); upload(\"/api/media/upload\") }", 2},
		{workbenchImportDTO, dto + "func f(){ os.WriteFile(path, data, 0600) }", 1},
		{"internal/module/ai/service/ai_workbench_files.go", "store.Upload(ctx, data)", 1},
		{"internal/module/ai/inbound/http/ai_workbench_resources_handle.go", "c.SaveUploadedFile(file, path)", 1},
	} {
		got, hit := evaluateMediaSource(tc.path, ".go", tc.src, mediaWhitelist, mediaBands)
		if hit >= 0 || len(got) != tc.want {
			t.Errorf("%s %q 应检出 %d 处，实际 %+v，文件级豁免 %d", tc.path, tc.src, tc.want, got, hit)
		}
	}
}
