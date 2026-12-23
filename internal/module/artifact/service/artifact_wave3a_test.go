package artifactservice

import (
	"context"
	"testing"

	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
)

func TestArtifactDetailRejectsInvalidUUIDBeforeDB(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()

	if _, err := svc.Detail(ctx, &artifactdto.DetailReq{PageID: "not-a-uuid", Hash: "h"}); err == nil || err.Error() != artifactenums.ErrInvalidParam {
		t.Fatalf("Detail 非 UUID pageId 应返回 ErrInvalidParam，实际 %v", err)
	}
	if _, err := svc.DetailByID(ctx, &artifactdto.DetailByIDReq{ID: "not-a-uuid"}); err == nil || err.Error() != artifactenums.ErrInvalidParam {
		t.Fatalf("DetailByID 非 UUID id 应返回 ErrInvalidParam，实际 %v", err)
	}
}
