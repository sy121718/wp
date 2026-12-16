package aiservice

import (
	"context"
	"time"

	aimodel "go_wp/internal/module/ai/model"
	"gorm.io/gorm"
)

// OpenAPIIdempotencyRecord 是一条幂等记录的原生事实（不含 HTTP 中间件类型）。
type OpenAPIIdempotencyRecord struct {
	RequestHash  string
	StatusCode   int
	ResponseBody []byte
}

// OpenAPIIdempotencyStore 是 api_idempotency 的服务层存储口。
type OpenAPIIdempotencyStore struct {
	m *aimodel.APIIdempotencyModel
}

func NewOpenAPIIdempotencyStore(db *gorm.DB) *OpenAPIIdempotencyStore {
	return &OpenAPIIdempotencyStore{m: aimodel.NewAPIIdempotencyModel(db)}
}

func (s *OpenAPIIdempotencyStore) Lookup(ctx context.Context, actor int64, method, route, key string) (OpenAPIIdempotencyRecord, bool, error) {
	if s == nil || s.m == nil {
		return OpenAPIIdempotencyRecord{}, false, nil
	}
	row, ok, err := s.m.Lookup(ctx, actor, method, route, key)
	if err != nil || !ok || row == nil {
		return OpenAPIIdempotencyRecord{}, false, err
	}
	return OpenAPIIdempotencyRecord{
		RequestHash:  row.RequestHash,
		StatusCode:   row.StatusCode,
		ResponseBody: row.ResponseBody,
	}, true, nil
}

func (s *OpenAPIIdempotencyStore) Save(ctx context.Context, actor int64, method, route, key, hash string, status int, body []byte) error {
	if s == nil || s.m == nil {
		return nil
	}
	return s.m.Save(ctx, &aimodel.APIIdempotencyRow{
		Actor: actor, Method: method, RoutePattern: route, IdemKey: key,
		RequestHash: hash, StatusCode: status, ResponseBody: body, CreateTime: time.Now(),
	})
}
