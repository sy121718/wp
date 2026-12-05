package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// jsonValidateGroupDTO 是嵌套结构：真实回归（数据规则条件组）就发生在这一层，
// 顶层必填通过、嵌套 condition_groups[i].logic 缺失时仍必须被拒。
type jsonValidateGroupDTO struct {
	Logic string `json:"logic" binding:"required,oneof=AND OR"`
}

// jsonValidateReq 只声明基础判据（必填 / 枚举 / 嵌套），业务规则不写进 DTO。
type jsonValidateReq struct {
	Name   string                 `json:"name" binding:"required,max=8"`
	Status int                    `json:"status" binding:"oneof=0 1"`
	Groups []jsonValidateGroupDTO `json:"groups" binding:"omitempty,dive"`
}

// TestJSONBindingValidatesDTO 证明 JSON 入口与表单/查询串共用同一套 binding tag 校验：
// 非法体必须在绑定期被拒，合法体必须原样通过，且两个入口（泛型与 Into）行为一致。
func TestJSONBindingValidatesDTO(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"合法", `{"name":"规则","status":1,"groups":[{"logic":"AND"}]}`, false},
		{"嵌套空集合合法", `{"name":"规则","status":0}`, false},
		{"缺必填", `{"status":1}`, true},
		{"超长", `{"name":"一二三四五六七八九","status":1}`, true},
		{"枚举越界", `{"name":"规则","status":2}`, true},
		{"嵌套缺 logic", `{"name":"规则","status":1,"groups":[{"logic":""}]}`, true},
		{"嵌套枚举越界", `{"name":"规则","status":1,"groups":[{"logic":"XOR"}]}`, true},
	}

	for _, tc := range cases {
		t.Run("BindJSON/"+tc.name, func(t *testing.T) {
			_, err := jsonContext(t, tc.body).BindJSON[jsonValidateReq]()
			assertJSONBindErr(t, err, tc.wantErr)
		})
		t.Run("BindJSONInto/"+tc.name, func(t *testing.T) {
			var dst jsonValidateReq
			err := jsonContext(t, tc.body).BindJSONInto(&dst)
			assertJSONBindErr(t, err, tc.wantErr)
			if err == nil && dst.Name != "规则" {
				t.Fatalf("合法体应完成绑定，得到 %+v", dst)
			}
		})
	}
}

// TestJSONBindingValidatesNestedSlice 单独证明切片元素被逐项校验：
// validator 默认不 dive 切片时，condition_groups 这类非法配置会被整段放行。
func TestJSONBindingValidatesNestedSlice(t *testing.T) {
	body := `{"name":"规则","status":1,"groups":[{"logic":"AND"},{"logic":"XOR"}]}`
	if _, err := jsonContext(t, body).BindJSON[jsonValidateReq](); err == nil {
		t.Fatal("切片第二个元素的非法 logic 应被拒绝")
	}
}

func jsonContext(t *testing.T, body string) *Ctx {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/items", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return NewContext(httptest.NewRecorder(), req)
}

func assertJSONBindErr(t *testing.T, err error, wantErr bool) {
	t.Helper()
	switch {
	case wantErr && err == nil:
		t.Fatal("非法 JSON 应在绑定期被拒，实际通过")
	case !wantErr && err != nil:
		t.Fatalf("合法 JSON 应绑定成功，实际 %v", err)
	}
}
