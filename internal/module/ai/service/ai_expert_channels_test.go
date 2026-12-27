package aiservice

import (
	"testing"

	"github.com/google/uuid"

	aidto "go_wp/internal/module/ai/dto"
)

func TestExpertChannelBindings(t *testing.T) {
	p := aidto.ExpertProfile{ID: uuid.NewString(), Version: 3, Name: "英区编辑", Base: "market_gb", Enabled: true, Instructions: "优先自然短句"}
	ref := "expert:" + p.ID + ":3"
	rows := []aidto.ExpertProfile{p}
	if got := channelExperts(rows, "en-GB"); len(got) != 1 || got[0].Ref != ref || got[0].Name != p.Name {
		t.Fatalf("角色选项 %+v", got)
	}
	if x, e := channelExpert(rows, ref, "en-US"); e != nil || x != p {
		t.Fatalf("无法选择英语市场角色 %+v %v", x, e)
	}
	for _, bad := range []string{"", "expert:" + p.ID + ":03", "expert:" + p.ID + ":2", ref + ":4", "market_gb"} {
		if _, e := channelExpert(rows, bad, ""); e == nil {
			t.Fatalf("接受非法或过期引用 %s", bad)
		}
	}
	if _, e := channelExpert(rows, ref, "ja"); e == nil {
		t.Fatal("接受错误语种")
	}
	for _, change := range []func(*aidto.ExpertProfile){
		func(x *aidto.ExpertProfile) { x.Enabled = false },
		func(x *aidto.ExpertProfile) { x.SkillKey = "knowledge_search" },
		func(x *aidto.ExpertProfile) { x.Reviewer = "researcher" },
		func(x *aidto.ExpertProfile) { x.Base = "security" },
	} {
		variant := p
		change(&variant)
		for _, lang := range []string{"", "en-US"} {
			blocked := []aidto.ExpertProfile{variant}
			if len(channelExperts(blocked, lang)) != 0 {
				t.Fatalf("意外提供不兼容角色 %+v", variant)
			}
			if _, err := channelExpert(blocked, ref, lang); err == nil {
				t.Fatalf("接受不兼容角色 %+v", variant)
			}
		}
	}
}
