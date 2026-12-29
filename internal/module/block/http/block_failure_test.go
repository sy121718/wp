package blockhttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

type detailFailure struct {
	blockcontract.BlockService
	err error
}

func (s detailFailure) Detail(context.Context, *blockdto.DetailReq) (*blockdto.BlockResp, error) {
	return nil, s.err
}

func TestDetailKeepsServiceFailureFacts(t *testing.T) {
	ctx := webtest.Context(httptest.NewRequest(http.MethodGet, "/api/block/detail?id=b1&projectId=p1", nil), httptest.NewRecorder())
	cause := fmt.Errorf("private detail: %w", blockcontract.ErrBlockInUse)
	cause = facing.WithFields(cause, map[string]facing.Msg{"id": {Fallback: "区块被引用"}})
	cause = facing.WithBlockedItems(cause, []facing.BlockedItem{{ID: "b1", Fallback: "区块被引用"}})
	h := NewHandle(detailFailure{err: cause}, nil)
	_, err := h.Detail(ctx)
	if !errors.Is(err, blockcontract.ErrBlockInUse) || web.ErrorStatus(err) != http.StatusConflict || facing.KeyOf(err) != blockenums.ErrBlockInUse {
		t.Fatalf("服务错误链或冲突事实丢失：%v", err)
	}
	msg := response.ResolveFailure(ctx, http.StatusConflict, "block", err)
	if msg.Fields["id"] != "区块被引用" || len(msg.Items) != 1 || msg.Items[0].ID != "b1" || strings.Contains(msg.Message, "private detail") {
		t.Fatalf("错误明细不符：%+v", msg)
	}
	internal := errors.New("private query details")
	h = NewHandle(detailFailure{err: internal}, nil)
	_, err = h.Detail(ctx)
	if !errors.Is(err, internal) || web.ErrorStatus(err) != http.StatusInternalServerError || strings.Contains(response.ResolveFailure(ctx, http.StatusInternalServerError, "block", err).Message, internal.Error()) {
		t.Fatalf("内部错误未被安全处理：%v", err)
	}
}

func TestBlockFormKeepsInputFieldsAndBodyLimit(t *testing.T) {
	for _, limit := range []int64{4096, 2} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/block/create", strings.NewReader("projectId=p1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Body = http.MaxBytesReader(rec, req.Body, limit)
		c := webtest.Context(req, rec)
		_, err := new(Handle).Create(c)
		if limit == 2 {
			if web.ErrorStatus(err) != http.StatusRequestEntityTooLarge {
				t.Fatalf("超限应返回 413：%v", err)
			}
			continue
		}
		var fields facing.FieldError
		if web.ErrorStatus(err) != http.StatusBadRequest || !errors.As(err, &fields) || fields.FieldMessages()["name"].Empty() {
			t.Fatalf("缺少 name 字段错误：%v", err)
		}
	}
}
