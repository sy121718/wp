package blockservice

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
)

type stubProjectReader struct {
	projectcontract.ProjectReader
	list []projectdto.ProjectResp
}

func (s stubProjectReader) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.list, nil
}

func TestListBlockSourceRefsPropagatesCtxCancelAndInvalidUUID(t *testing.T) {
	svc := NewService(nil, stubProjectReader{list: []projectdto.ProjectResp{{ID: uuid.NewString()}}}, nil)

	refs, err := svc.ListBlockSourceRefs(context.Background(), "not-a-uuid")
	if err != nil || len(refs) != 0 {
		t.Fatalf("非法 UUID 应直接返回空且无错，实际 refs=%v err=%v", refs, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = svc.ListBlockSourceRefs(ctx, uuid.NewString())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ctx 取消时必须返回 context.Canceled，不得静默吞错，实际 %v", err)
	}
}

func TestServiceRejectsMalformedUUIDs(t *testing.T) {
	svc := NewService(nil, nil, nil)
	ctx := context.Background()

	if _, err := svc.List(ctx, &blockdto.ListReq{ProjectID: "bad-project"}); err == nil {
		t.Fatal("List 非法 projectId 应返回错误")
	} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusBadRequest {
		t.Fatalf("List 非法 projectId 应为 400，实际 status=%d ok=%v err=%v", st, ok, err)
	}

	if _, err := svc.Detail(ctx, &blockdto.DetailReq{ID: "bad-id", ProjectID: uuid.NewString()}); !errors.Is(err, blockcontract.ErrNotFound) {
		t.Fatalf("Detail 非法 id 应返回 ErrNotFound，实际 %v", err)
	}
	if _, err := svc.Detail(ctx, &blockdto.DetailReq{ID: uuid.NewString(), ProjectID: "bad-project"}); err == nil {
		t.Fatal("Detail 非法 projectId 应返回错误")
	} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusBadRequest {
		t.Fatalf("Detail 非法 projectId 应为 400，实际 status=%d ok=%v err=%v", st, ok, err)
	}

	if _, err := svc.Create(ctx, &blockdto.CreateReq{ProjectID: "bad-project", Name: "x"}); err == nil {
		t.Fatal("Create 非法 projectId 应返回错误")
	} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusBadRequest {
		t.Fatalf("Create 非法 projectId 应为 400，实际 status=%d ok=%v err=%v", st, ok, err)
	}

	p := svc.L10nProvider()
	if err := p.VerifyOwner(ctx, nil, "bad-project", uuid.NewString()); !errors.Is(err, l10n.ErrNotFound) {
		t.Fatalf("L10n VerifyOwner 非法 projectId 应返回 l10n.ErrNotFound，实际 %v", err)
	}
	if _, err := p.Slots(ctx, nil, uuid.NewString(), "bad-entity"); !errors.Is(err, l10n.ErrNotFound) {
		t.Fatalf("L10n Slots 非法 entityId 应返回 l10n.ErrNotFound，实际 %v", err)
	}
}

func TestBulkBlockedErrorStatusAndKey(t *testing.T) {
	cases := []struct {
		name       string
		items      []facing.BlockedItem
		wantKey    string
		wantStatus int
	}{
		{
			name:       "全部不存在",
			items:      []facing.BlockedItem{{ID: "a", ReasonKey: blockenums.ErrBlockNotFound}},
			wantKey:    blockenums.ErrBlockNotFound,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "全部被引用",
			items:      []facing.BlockedItem{{ID: "a", ReasonKey: blockenums.ErrBlockInUse}},
			wantKey:    blockenums.ErrBlockInUse,
			wantStatus: http.StatusConflict,
		},
		{
			name: "混合不存在与被引用",
			items: []facing.BlockedItem{
				{ID: "a", ReasonKey: blockenums.ErrBlockNotFound},
				{ID: "b", ReasonKey: blockenums.ErrBlockInUse},
			},
			wantKey:    blockenums.ErrBlockInUse,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "包含内部错误",
			items:      []facing.BlockedItem{{ID: "a", ReasonKey: blockenums.MsgInternalError}},
			wantKey:    blockenums.MsgInternalError,
			wantStatus: http.StatusInternalServerError,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := newBulkBlockedError(tc.items)
			if err.Error() != tc.wantKey {
				t.Fatalf("key = %q, want %q", err.Error(), tc.wantKey)
			}
			if st, ok := facing.StatusOf(err); !ok || st != tc.wantStatus {
				t.Fatalf("status = (%d, %v), want (%d, true)", st, ok, tc.wantStatus)
			}
		})
	}
}
