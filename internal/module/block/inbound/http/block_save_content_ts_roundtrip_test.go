package blockhttp

import (
	"context"
	"fmt"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	blockdto "go_wp/internal/module/block/dto"
)

// 跨端联动的 TS → Go 方向：编辑器宿主（浏览器侧真实实现）组装出的区块保存请求体，
// 必须能被真实 binder 绑定进 blockdto.SaveContentReq，且各字段落在预期位置。
//
// 为什么不能只测 Go 侧：字段名是两边各写一次的隐性契约（spec 的 documentKey /
// versionKey 在浏览器侧，json tag 在 Go 侧）。任何一边改名，纯 Go 测试仍全绿，
// 故障要等到用户在编辑器里点保存才暴露。本用例让真实 JS 产出请求、真实 binder 消费，
// 把这条契约钉在测试里。
//
// 只验证「字段接线」，不验证业务规则：service 是记录型桩，断言的是它收到的值。

// tsHostSaveProbe 在 node 里求值 editor-app/host.js 并打印捕获到的保存请求。
//
// 用 --input-type=module 直接 import 源码，不复制一份 JS 到测试里 ——
// 迁移到 TS 之后这里读到的就是转译产物，契约跟着真源走。
const tsHostSaveProbe = `
import { createEditorHost } from %q;

const meta = {
    pageId: 'blk-42',
    blockName: '页脚',
    target: {
        type: 'block',
        save: { path: '/admin/blocks/save-content' },
        saveBody: {
            idKey: 'id', documentKey: 'document', versionKey: 'expectedVersion',
            extras: { name: 'blockName' }
        }
    }
};

let captured = null;
globalThis.window = { location: { href: 'http://localhost/' }, origin: 'http://localhost' };
globalThis.fetch = async (url, init) => {
    captured = { url, body: JSON.parse(init.body) };
    return { ok: true, status: 200, text: async () => '' };
};
const host = createEditorHost({
    meta,
    csrfHeaders: (h) => h,
    csrfToken: () => 'csrf'
});

const doc = {
    root: [{
        id: 'n1', type: 'core.heading',
        props: { text: '标题', level: 2 },
        children: [{ id: 'n2', type: 'core.text', props: { text: '正文' }, children: [] }]
    }],
    settings: { theme: 'default' }
};

await host.save({ draftVersion: 7, doc }, JSON.stringify(doc));
process.stdout.write(JSON.stringify(captured));
`

// captureBlockService 记录 SaveBlockContent 实际传给 service 的 UpdateReq。
type captureBlockService struct {
	stubBlockService
	updateReq *blockdto.UpdateReq
}

func (s *captureBlockService) Update(_ context.Context, req *blockdto.UpdateReq) (*blockdto.BlockResp, error) {
	s.updateReq = req
	return &blockdto.BlockResp{ID: req.ID, Name: req.Name}, nil
}

// hostSaveBody 运行真实 host.js，返回它组装出的请求体。
func hostSaveBody(t *testing.T) []byte {
	t.Helper()
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("未找到 node，跳过 TS → Go 契约联动测试")
	}
	// 浏览器用的是合成后的静态目录，宿主和编辑器依赖在源码中分属不同目录。
	root := t.TempDir()
	for _, name := range []string{"js/editor-app/host.js", "js/editor/i18n.js"} {
		data, err := templates.AssetFile(name)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	url := "file://" + filepath.ToSlash(filepath.Join(root, "js/editor-app/host.js"))
	cmd := exec.Command(nodeBin, "--input-type=module", "--eval", fmt.Sprintf(tsHostSaveProbe, url))
	// node 会往 stderr 打 MODULE_TYPELESS_PACKAGE_JSON 之类的警告；stdout 只留探针的 JSON。
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node 求值 host.js 失败: %v\n%s", err, stderr.String())
	}
	var got struct {
		URL  string          `json:"url"`
		Body json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("解析宿主探针输出失败: %v\n原始输出: %s", err, out)
	}
	if got.URL != "/admin/blocks/save-content" {
		t.Fatalf("宿主把区块保存发到了 %q，与 Go 路由不一致", got.URL)
	}
	return got.Body
}

func TestBlockSaveBodyFromHostBindsIntoRealDTO(t *testing.T) {
	svc := &captureBlockService{
		stubBlockService: stubBlockService{detail: &blockdto.BlockResp{ID: "blk-42", Name: "页脚", Version: 7}},
	}
	body := hostSaveBody(t)

	status, raw := saveContentResp(t, svc, string(body))
	if status != http.StatusOK {
		t.Fatalf("宿主组装的请求被真实 binder 拒绝（%d）：%s", status, firstBlockN(raw, 600))
	}
	if svc.updateReq == nil {
		t.Fatal("绑定成功但 service 没收到 UpdateReq：字段名对不上就会落在这里")
	}

	req := svc.updateReq
	if req.ID != "blk-42" {
		t.Errorf("ID 绑定为 %q，宿主的 idKey 与 Go 的 json:\"id\" 不一致", req.ID)
	}
	if req.ExpectedVersion != 7 {
		t.Errorf("ExpectedVersion 绑定为 %d（期望 7）：宿主 versionKey 或 Go 的类型口径变了", req.ExpectedVersion)
	}
	if req.Name != "页脚" {
		t.Errorf("Name 绑定为 %q（期望「页脚」）：extras 的 name←blockName 映射断了", req.Name)
	}

	// 文档必须逐字段原样到达，不能被中间层改写或丢字段。
	var gotDoc, wantDoc map[string]any
	if err := json.Unmarshal(req.Document, &gotDoc); err != nil {
		t.Fatalf("Document 不是合法 JSON 对象: %v", err)
	}
	want := `{"root":[{"id":"n1","type":"core.heading","props":{"text":"标题","level":2},` +
		`"children":[{"id":"n2","type":"core.text","props":{"text":"正文"},"children":[]}]}],` +
		`"settings":{"theme":"default"}}`
	if err := json.Unmarshal([]byte(want), &wantDoc); err != nil {
		t.Fatalf("用例自身文档不是合法 JSON: %v", err)
	}
	if fmt.Sprint(gotDoc) != fmt.Sprint(wantDoc) {
		t.Errorf("文档在跨端途中被改写：\n实际 %s\n期望 %s", gotDoc, wantDoc)
	}
}

// 负例：把页面宿主的字段名（draftDocument / draftPath）发给区块端点必须失败。
//
// 这正是任务书点名的「两个字段写反」场景 —— 在 Go 侧它表现为缺 id 的绑定错误，
// 而不是静默写入一份空文档。
func TestBlockSaveRejectsPageStyleBody(t *testing.T) {
	svc := &captureBlockService{
		stubBlockService: stubBlockService{detail: &blockdto.BlockResp{ID: "blk-42", Version: 7}},
	}
	status, raw := saveContentResp(t, svc,
		`{"draftPath":"/demo","draftDocument":{"root":[]},"expectedVersion":7}`)

	if status != http.StatusBadRequest {
		t.Fatalf("页面式请求体应被区块端点拒绝为 400，实际 %d：%s", status, firstBlockN(raw, 400))
	}
	if svc.updateReq != nil {
		t.Fatal("绑定已失败，文档不能落库")
	}
}

// 宿主产出的键集合必须与区块 DTO 的 json tag 逐字一致（防止只改一侧）。
func TestBlockSaveBodyKeysMatchDTO(t *testing.T) {
	body := hostSaveBody(t)

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(body, &keys); err != nil {
		t.Fatalf("宿主请求体不是 JSON 对象: %v", err)
	}
	for _, want := range []string{"id", "document", "expectedVersion", "name"} {
		if _, ok := keys[want]; !ok {
			t.Errorf("宿主请求体缺 %q 键：Go 侧 SaveContentReq 的 json tag 是这个名字", want)
		}
	}
	if !strings.Contains(string(body), `"document"`) {
		t.Fatal("宿主产出的请求体里没有 document 键")
	}
}
