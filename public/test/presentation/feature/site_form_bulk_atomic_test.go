package feature

import (
	"errors"
	"strconv"
	"testing"

	"github.com/google/uuid"

	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	"go_wp/public/test/support"
)

func TestFormInboxBatchRejectsOtherProjectAndPreservesData(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := t.Context()
	project, other := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, project, "收件工程")
	support.SeedProjectRow(t, db, other, "其他工程")
	svc := presentationservice.NewService(db, nil, nil, projectservice.NewService(db), nil, nil)
	insert := func(projectID string) int64 {
		t.Helper()
		var id int64
		if err := db.Raw(`INSERT INTO site_form_submissions(project_id, source_type, source_id, form_node_id, payload, locale) VALUES (?, 'page', ?, 'signup', '{}', 'zh-CN') RETURNING id`, projectID, uuid.NewString()).Scan(&id).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second, outside := insert(project), insert(project), insert(other)
	otherID := strconv.FormatInt(outside, 10)
	formatIDs := func(ids ...int64) []string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			out = append(out, strconv.FormatInt(id, 10))
		}
		return out
	}
	change := func(ids []string) error {
		return svc.BulkUpdateFormSubmissionStatus(ctx, &presentationdto.SiteFormInboxBulkStatusFormReq{ProjectID: project, IDs: ids, Status: "handled"})
	}
	remove := func(ids []string) error {
		return svc.BulkDeleteFormSubmissions(ctx, &presentationdto.SiteFormInboxBulkDeleteFormReq{ProjectID: project, IDs: ids})
	}
	for _, act := range []func([]string) error{change, remove} {
		err := act(formatIDs(first, outside))
		var blocked facing.BlockedError
		if !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].ID != otherID {
			t.Fatalf("工程外记录应按不存在拒绝整批：%v", err)
		}
		var status string
		if err := db.Table("site_form_submissions").Select("status").Where("id = ?", first).Scan(&status).Error; err != nil || status != "unread" {
			t.Fatalf("拒绝的批次改动或删除了原收件：%q，%v", status, err)
		}
	}
	if err := change(formatIDs(first, second)); err != nil {
		t.Fatal(err)
	}
	var updated int64
	if err := db.Table("site_form_submissions").Where("id IN ? AND status = 'handled'", []int64{first, second}).Count(&updated).Error; err != nil || updated != 2 {
		t.Fatalf("合法批次应更新两条：%d，%v", updated, err)
	}
	if err := remove(formatIDs(first, second)); err != nil {
		t.Fatal(err)
	}
	var remaining int64
	if err := db.Table("site_form_submissions").Where("id IN ?", []int64{first, second, outside}).Count(&remaining).Error; err != nil || remaining != 1 {
		t.Fatalf("应仅保留其他工程的收件：%d，%v", remaining, err)
	}
}
