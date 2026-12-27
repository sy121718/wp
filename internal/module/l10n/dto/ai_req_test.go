package l10ndto

import "testing"

func TestAIRequestScope(t *testing.T) {
	for _, tc := range []struct {
		action, mode, entity, path, lang string
		valid                            bool
	}{
		{"enqueue", "manual", "x", "title", "en", true},
		{"enqueue", "manual", "", "title", "en", false},
		{"enqueue", "manual", "x", "", "en", false},
		{"enqueue", "entity", "x", "", "en", true},
		{"enqueue", "entity", "", "", "en", false},
		{"enqueue", "entity", "x", "", "", false},
		{"enqueue", "entity", "x", "title", "en", false},
		{"enqueue", "all", "x", "", "", true},
		{"enqueue", "all", "", "", "", false},
		{"enqueue", "all", "x", "", "en", false},
		{"enqueue", "batch", "", "", "en", true},
		{"enqueue", "batch", "x", "", "en", false},
		{"enqueue", "batch", "", "title", "en", false},
		{"enqueue", "batch", "", "", " en", false},
		{"enqueue", "", "", "", "en", false},
		{"approve", "entity", "x", "", "en", false},
		{"approve", "batch", "", "", "en", true},
		{"cancel", "", "x", "", "", true},
		{"cancel", "", "", "", "", false},
	} {
		req := AIReq{ProjectID: "p", EntityType: "page", EntityID: tc.entity, SlotPath: tc.path, Lang: tc.lang, Action: tc.action, Mode: tc.mode}
		if err := req.Validate(); (err == nil) != tc.valid {
			t.Errorf("请求范围判定错误 %+v %v", tc, err)
		}
	}
}
