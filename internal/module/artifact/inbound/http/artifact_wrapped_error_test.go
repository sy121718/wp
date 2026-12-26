package artifacthttp

import (
	"context"
	"fmt"
	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	en "go_wp/internal/module/artifact/enums"
	"go_wp/pkg/web"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArtifactDetailWrappedErrors(t *testing.T) {
	for _, tc := range []struct {
		key  string
		want int
	}{{en.ErrArtifactNotFound, 404}, {en.ErrInvalidParam, 400}} {
		stub := &artifactDetailStub{byIDFn: func(context.Context, *artifactdto.DetailByIDReq) (*artifactdto.ArtifactResp, error) {
			return nil, fmt.Errorf("private-context: %w", en.Err(tc.key))
		}}
		r := web.New(nil)
		r.GET("/api/artifact/detail", ArtifactDetail(stub)).JSON().OnSuccess(artifactenums.MsgArtifactFound)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "/api/artifact/detail?id=sample", nil))
		if rec.Code != tc.want || strings.Contains(rec.Body.String(), "private-context") {
			t.Errorf("期望 %d，实际 %d，正文 %s", tc.want, rec.Code, rec.Body.String())
		}
	}
}
