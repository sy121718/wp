package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
)

func TestActionAndEndpointDeclarations(t *testing.T) {
	action, err := actionDeclarations()
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"export interface ActionResponse", "message: string;", "code: number;", "data?: UIMessage;", "fields?: Record<string, string>;", "items?: Array<UIItem>;"} {
		if !strings.Contains(string(action), part) {
			t.Fatalf("缺少 %s\n%s", part, action)
		}
	}
	for _, msg := range []response.ActionResponse{{Code: 200, Message: "ok"}, {Code: 422, Message: "bad", Data: &response.UIMessage{Message: "hidden", Fields: map[string]string{"name": "missing"}}}} {
		raw, err := json.MarshalCompat(msg)
		if err != nil || strings.Contains(string(raw), "hidden") || strings.Contains(string(raw), "null") || strings.Contains(string(raw), `"data"`) != (msg.Data != nil) {
			t.Fatalf("实际回执不符 %s %v", raw, err)
		}
	}
	browser, err := browserJSONDeclarations()
	if err != nil {
		t.Fatal(err)
	}
	app, err := applicationJSONDeclarations()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{"application-json.generated.d.ts": app, "action.generated.d.ts": action, "browser-contracts.generated.d.ts": browser} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	fixture := `import type {ActionResponse} from './action.generated.d.ts';
import './browser-contracts.generated.d.ts';
const ok: ActionResponse = {code: 200, message:"ok"};
const bad: ActionResponse = {code: 409,message:"bad",data:{items:[{message:"item"}],fields:{title:"bad"}}};
// @ts-expect-error data 在无明细时省略，不是 null
const nil: ActionResponse = {code:200,message:"ok",data:null};
// @ts-expect-error 缺少必需消息
const missing: ActionResponse = {code:200};
// @ts-expect-error 拒绝业务对象
const extra: ActionResponse = {code:200,message:"ok",data:{id:"1"}};
type Query = WPBrowserEndpoints['GET /api/product/tag/products']['input'];
const query: Query = {id:"1",page:"1"};
type PageQuery = WPBrowserEndpoints['GET /api/page/list']['input'];
const params: PageQuery = {projectId:"p",status:["draft","published"]};
const search = new URLSearchParams({projectId:params.projectId});
params.status?.forEach(status => search.append("status", status));
// @ts-expect-error 重复键不接受逗号拼接
const collapsed: PageQuery = {projectId:"p",status:"draft,published"};
// @ts-expect-error 查询参数使用 form 名称
const wrongName: PageQuery = {projectId:"p",statuses:["published"]};
type Navigation = WPBrowserEndpoints['POST /workbench/navigation/create'];
const encoding: Navigation["encoding"] = "form";
const body = new URLSearchParams({projectId:"p",title:"首页",path:"/",kind:"page"} satisfies Navigation["input"]);
// @ts-expect-error 导航表单缺少工程
const missingProject: Navigation["input"] = {title:"首页",path:"/",kind:"page"};
// @ts-expect-error 字段必须以字符串编码
const badKind: Navigation["input"] = {projectId:"p",title:"首页",path:"/",kind:0};
// @ts-expect-error 必填字段不能更名
const renamed: Query = {tagId:"1"};
// @ts-expect-error 缺必填标签
const absent: Query = {};
// @ts-expect-error 方法错误
type BadMethod = WPBrowserEndpoints['POST /api/product/tag/products'];
// @ts-expect-error 未知路径
type UnknownRoute = WPBrowserEndpoints['GET /private'];
// @ts-expect-error 错误响应字段
type BadOutput = NonNullable<WPBrowserEndpoints['GET /api/product/tag/products']['data']>['unknown'];
// @ts-expect-error 上传不能拿字符串充当文件
const upload: WPBrowserEndpoints['POST /api/media/upload']['input'] = {file:"path"};
`
	file := filepath.Join(dir, "usage.ts")
	if err := os.WriteFile(file, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	check := func() error {
		cmd := exec.Command("go", "tool", "tsgo", "--ignoreConfig", "--noEmit", "--strict", "--skipLibCheck", "false", "--moduleResolution", "bundler", "--module", "esnext", "--target", "es2022", file)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Log(string(out))
			return err
		}
		return nil
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "action.generated.d.ts"), append(action, []byte("\nexport type Broken = UnknownType;")...), 0600); err != nil {
		t.Fatal(err)
	}
	if check() == nil {
		t.Fatal("声明自身错误未被发现")
	}
}

func TestEmbeddedAndDuplicateContracts(t *testing.T) {
	type Base struct {
		ID string `json:"id"`
	}
	type Composite struct {
		Base
		Title string `json:"title"`
	}
	type Conflict struct {
		Base
		Other string `json:"id"`
	}
	type Optional struct{ *Base }
	for _, codec := range []wireCodec{wireHTTP, wireJSONX} {
		got, err := jsonDeclarations(codec, typeSource{typ: reflect.TypeFor[Composite]()}, typeSource{typ: reflect.TypeFor[Optional]()})
		if err != nil || !strings.Contains(string(got), "id: string;") || !strings.Contains(string(got), "id?: string;") {
			t.Fatalf("嵌入字段 %s %v", got, err)
		}
		if _, err := jsonDeclarations(codec, typeSource{typ: reflect.TypeFor[Conflict]()}); err == nil {
			t.Fatal("嵌入冲突不应猜测")
		}
		if _, err := jsonDeclarations(codec, typeSource{typ: reflect.TypeFor[Base](), name: "A"}, typeSource{typ: reflect.TypeFor[Base](), name: "B"}); err == nil {
			t.Fatal("同一类型多次命名未拒绝")
		}
	}
}
