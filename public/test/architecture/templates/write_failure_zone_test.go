package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/view/jet"
)

// TestWriteFormsHaveResolvableFailureZone 守住写基座的失败区覆盖。
//
// 判据：
//   - 含可编辑字段的 data-write 表单必须能解析到失败区：表单内 [data-write-status]，
//     或位于一个 [data-write-host] 内、且该 host 有唯一的 [data-write-status]。
//   - 纯批量/行操作表单（只有 hidden / checkbox / button）是 action-only，允许由基座
//     toast 兜底；不为了清零给 71 个行操作表单硬塞盒子。
//   - 少数输入表单把失败区放在宿主上；这些文件必须显式登记，防止新增输入表单静默漏掉。
//
// write-base.statusOf 的实际语义：先找 form 内 status；否则 closest('[data-write-host]')
// 内必须恰好有一个不在 form 内的 status。测试用文件级覆盖核对这些宿主文件，
// 真实点击/失败行为由 write-base 浏览器用例覆盖。
func TestWriteFormsHaveResolvableFailureZone(t *testing.T) {
	// 多语言对照表格：每个语言单元格各有一个行内保存表单，失败统一进列表卡头部的
	// 唯一 status 与 #i18n-write-result —— 每格再塞一份提示只会把表格撑乱。
	hostCovered := map[string]string{
		"admin/system/i18n.html": "行内译文保存共用列表卡头部的唯一失败区",
	}
	roots := []struct {
		path   string
		prefix string
	}{
		{".", ""},
		{"../../pkg/view/ui/templates", "pkg/view/ui/templates/"},
	}

	formRe := regexp.MustCompile(`(?is)<form\b[^>]*\sdata-write(?:[\s=][^>]*)?>(.*?)</form>`)
	tagRe := regexp.MustCompile(`(?is)<(input|select|textarea)\b[^>]*>`)
	typeRe := regexp.MustCompile(`(?i)\btype\s*=\s*["']([^"']+)`)

	shell := adminTemplateSource(t, "form_shell.html")
	_, formOpen, found := strings.Cut(shell, "{{block formOpen(")
	formOpen, _, _ = strings.Cut(formOpen, "{{block ")
	if !found || !strings.Contains(formOpen, "data-write-status") {
		t.Fatal("公共写表单 formOpen 缺少失败区")
	}
	checked, hostFiles := 0, map[string]bool{}
	for _, root := range roots {
		err := filepath.WalkDir(root.path, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == ".git" {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".html") {
				return nil
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			// x-write 表单由 formOpen 生成失败区。展开后再查原生表单，
			// 防止把 data-write-feedback 等配置属性误读成 data-write。
			src, err := jet.ExpandAdminSugar(filepath.ToSlash(path), string(raw))
			if err != nil {
				return err
			}
			rel := strings.TrimPrefix(filepath.ToSlash(path), "./")
			if root.prefix != "" {
				rel = root.prefix + strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(root.path)+"/")
			}
			for _, m := range formRe.FindAllStringSubmatchIndex(src, -1) {
				block := src[m[2]:m[3]]
				if !hasEditableField(block, tagRe, typeRe) {
					continue
				}
				checked++
				if strings.Contains(block, "data-write-status") {
					continue
				}
				reason, ok := hostCovered[rel]
				if !ok {
					line := strings.Count(src[:m[0]], "\n") + 1
					t.Errorf("%s:%d 输入型 data-write 表单没有失败区：表单内加 data-write-status，或登记到 hostCovered 并确认宿主有唯一 status",
						rel, line)
					continue
				}
				hostFiles[rel] = true
				if !strings.Contains(src, "data-write-host") || !strings.Contains(src, "data-write-status") {
					t.Errorf("%s 已登记宿主失败区（%s），但文件里找不到 data-write-host 或 data-write-status", rel, reason)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", root.path, err)
		}
	}
	if checked == 0 {
		t.Fatal("没有扫到任何含可编辑字段的 data-write 表单，判据成了空转")
	}
	for rel, reason := range hostCovered {
		if !hostFiles[rel] {
			t.Errorf("%s 已登记宿主失败区（%s），但已没有需要宿主兜底的输入表单；请删除这条登记", rel, reason)
		}
	}
}

// hasEditableField 判断表单块里是否有需要用户修正/保留的输入控件。
// 只有 hidden / checkbox / radio / 按钮的表单属于 action-only，允许 toast 兜底。
func hasEditableField(block string, tagRe, typeRe *regexp.Regexp) bool {
	if strings.Contains(strings.ToLower(block), "contenteditable") {
		return true
	}
	for _, m := range tagRe.FindAllStringSubmatch(block, -1) {
		switch strings.ToLower(m[1]) {
		case "select", "textarea":
			return true
		case "input":
			typ := "text"
			if tm := typeRe.FindStringSubmatch(m[0]); len(tm) > 1 {
				typ = strings.ToLower(tm[1])
			}
			switch typ {
			case "hidden", "checkbox", "radio", "button", "submit", "reset", "image":
				continue
			}
			return true
		}
	}
	return false
}
