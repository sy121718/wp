package buildservice

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	builddto "go_wp/internal/module/build/dto"
	buildenums "go_wp/internal/module/build/enums"
	"go_wp/pkg/facing"
)

func TestBuildServiceRejectsInvalidProjectUUID(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()

	if _, err := svc.Stats(ctx, "not-uuid"); err == nil || err.Error() != buildenums.ErrInvalidParam {
		t.Fatalf("Stats 非法 projectId 应返回 ErrInvalidParam，实际 %v", err)
	}
	if _, err := svc.List(ctx, &builddto.ListReq{ProjectID: "not-uuid"}); err == nil || err.Error() != buildenums.ErrInvalidParam {
		t.Fatalf("List 非法 projectId 应返回 ErrInvalidParam，实际 %v", err)
	}
	if err := svc.Retry(ctx, "not-uuid", "1"); err == nil || err.Error() != buildenums.ErrInvalidParam {
		t.Fatalf("Retry 非法 projectId 应返回 ErrInvalidParam，实际 %v", err)
	}
	if _, _, err := svc.Enqueue(ctx, &builddto.EnqueueReq{
		SourceType: "page", SourceID: uuid.NewString(), ProjectID: "not-uuid",
	}); err == nil || err.Error() != buildenums.ErrInvalidParam {
		t.Fatalf("Enqueue 非法 projectId 应返回 ErrInvalidParam，实际 %v", err)
	}
	if _, err := svc.EnqueueBatch(ctx, []*builddto.EnqueueReq{{
		SourceType: "page", SourceID: uuid.NewString(), ProjectID: "not-uuid",
	}}); err == nil || err.Error() != buildenums.ErrInvalidParam {
		t.Fatalf("EnqueueBatch 非法 projectId 应返回 ErrInvalidParam，实际 %v", err)
	}
}

func TestBuildEnumsDeclareHTTPStatus(t *testing.T) {
	for _, tc := range []struct {
		key  string
		want int
	}{
		{buildenums.ErrJobNotFound, http.StatusNotFound},
		{buildenums.ErrJobPending, http.StatusConflict},
		{buildenums.ErrInvalidParam, http.StatusBadRequest},
		{buildenums.ErrExecutorMissing, http.StatusInternalServerError},
	} {
		if st, ok := facing.StatusOf(buildenums.Err(tc.key)); !ok || st != tc.want {
			t.Fatalf("%s status=(%d,%v), want (%d,true)", tc.key, st, ok, tc.want)
		}
	}
}
