package aiservice

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	aimodel "go_wp/internal/module/ai/model"
	mw "go_wp/pkg/middleware"
)

const idempotencyWindow = 24 * time.Hour

type OpenAPIIdempotencyStore struct{ m *aimodel.APIIdempotencyModel }

func NewOpenAPIIdempotencyStore(db *gorm.DB) *OpenAPIIdempotencyStore {
	return &OpenAPIIdempotencyStore{m: aimodel.NewAPIIdempotencyModel(db)}
}

func (s *OpenAPIIdempotencyStore) Claim(ctx context.Context, actor int64, method, route, key, hash string) (mw.IdempotencyRecord, bool, error) {
	if s == nil || s.m == nil {
		return mw.IdempotencyRecord{}, false, errors.New("幂等台账不可用")
	}
	now := time.Now()
	row := aimodel.APIIdempotencyRow{Actor: actor, Method: method, RoutePattern: route, IdemKey: key, RequestHash: hash, CreateTime: now}
	acquired, err := s.m.Claim(ctx, &row, now.Add(-idempotencyWindow))
	return mw.IdempotencyRecord{ID: row.ID, RequestHash: row.RequestHash, StatusCode: row.StatusCode, ResponseBody: row.ResponseBody}, acquired, err
}

// Finish 记录已完成的响应，不以 4xx 推断业务未写入。超时、中断及服务错误可能已经提交，继续占位等待核对。
func (s *OpenAPIIdempotencyStore) Finish(ctx context.Context, id int64, status int, body []byte) error {
	if !mw.ReplayableStatus(status) {
		return nil
	}
	return s.m.Complete(ctx, id, status, body, time.Now())
}

func (s *OpenAPIIdempotencyStore) PurgeExpired(ctx context.Context) error {
	return s.m.PurgeExpired(ctx, time.Now().Add(-idempotencyWindow))
}

func (s *AccessTokenService) PurgeExpiredActingAs(ctx context.Context) error {
	return s.tokens.PurgeExpiredActingAs(ctx, time.Now())
}
