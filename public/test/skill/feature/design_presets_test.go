package feature

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

// 从工作台的实际召回入口验证首次使用、作者覆盖和跨空间隔离。
func TestDesignPresetRecall(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	knowledge := knowledgeservice.New(db, nil)
	skills := skillservice.New(db, knowledge, nil)
	project := uuid.NewString()
	other := uuid.NewString()
	seedProject(t, db, project, "品牌设计")
	seedProject(t, db, other, "另一品牌")
	person := actor.WithActor(t.Context(), actor.Actor{ID: 17})
	for _, id := range []string{project, ""} {
		text, err := skills.RecallDesign(person, id, "dining", "餐饮")
		if err != nil || !strings.Contains(text, "冲煮") {
			t.Fatalf("空空间 %q 未召回餐饮预设 %q %v", id, text, err)
		}
	}
	for _, tc := range []struct{ id, text string }{{project, "本店只做预约制杯测"}, {"", "个人偏好深色杂志排版"}} {
		if err := knowledge.Import(person, &knowledgedto.KnowledgeImportReq{Project: tc.id, DocKey: "design-dining", Title: "设计要求", Content: tc.text}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		id   string
		uid  int64
		want string
	}{{project, 17, "本店只做预约制杯测"}, {other, 17, "冲煮"}, {"", 17, "个人偏好深色杂志排版"}, {"", 18, "冲煮"}} {
		ctx := actor.WithActor(t.Context(), actor.Actor{ID: tc.uid})
		text, err := skills.RecallDesign(ctx, tc.id, "dining", "餐饮")
		if err != nil || !strings.Contains(text, tc.want) {
			t.Fatalf("账号 %d 空间 %q 召回错误 %q %v", tc.uid, tc.id, text, err)
		}
	}
	hits, err := knowledge.Search(person, knowledgecontract.SearchReq{ProjectID: project, Query: "design-motion", Limit: 1})
	if err != nil || len(hits) != 1 || hits[0].DocKey != "design-motion" || hits[0].SourceType != "preset" || hits[0].Scope != "platform" {
		t.Fatalf("应能独立检索动效预设并识别来源 %+v %v", hits, err)
	}
}
