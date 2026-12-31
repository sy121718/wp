package feature

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	pipeline "go_wp/internal/builder/publish"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/pageaudit"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

// 单个语种不合格时，其他语种也不能提前改变发布记录和激活文件。
func TestPresentationArtifactAuditPreservesAllLanguages(t *testing.T) {
	var paths []string
	var failKey string
	audit := func(ctx context.Context, path string, html []byte) (pageaudit.Report, error) {
		r, err := support.MobileAudit(ctx, path, html)
		if err != nil {
			return r, err
		}
		if failKey == "" {
			return r, nil
		}
		paths = append(paths, path)
		if len(paths) == 2 {
			switch failKey {
			case presentationenums.ErrAuditAssets:
				r.Passed = false
				r.Issues = []pageaudit.Issue{{Category: "best-practices", Kind: "network", Blocking: true}}
			case presentationenums.ErrPageAudit:
				return r, errors.New("private-measurement-error")
			}
		}
		return r, nil
	}
	f := newMenuFenceWithRoutes(t, nil, presentationservice.WithPerformanceAudit(audit))
	ctx := t.Context()
	before, err := f.model.GetPublication(ctx, f.instance, "zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	enableDetailLocales(t, f)
	fs := sitePublicationStore(t, f.siteID)
	for _, tt := range []struct {
		key    string
		status int
		batch  bool
	}{
		{presentationenums.ErrAuditAssets, http.StatusConflict, true},
		{presentationenums.ErrAuditAssets, http.StatusConflict, false},
		{presentationenums.ErrPageAudit, http.StatusServiceUnavailable, true},
		{presentationenums.ErrPageAudit, http.StatusServiceUnavailable, false},
	} {
		t.Run(tt.key, func(t *testing.T) {
			paths = nil
			failKey = tt.key
			var err error
			if tt.batch {
				err = f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{SiteID: f.siteID, EntityID: f.entity}})
			} else {
				err = f.pres.RebuildInstance(ctx, f.instance)
			}
			if status, _ := facing.StatusOf(err); status != tt.status || facing.KeyOf(err) != tt.key || strings.Contains(err.Error(), "private-measurement-error") {
				t.Fatalf("检测失败未按业务错误返回 %d %v", status, err)
			}
			if len(paths) != 2 || paths[0] == paths[1] {
				t.Fatalf("检测应覆盖不同的编译路径 %v", paths)
			}
			after, e := f.model.GetPublication(ctx, f.instance, "zh-CN")
			if e != nil || after.ArtifactHash != before.ArtifactHash || !after.PublishedAt.Equal(before.PublishedAt) {
				t.Fatalf("原发布记录发生变化 %v %+v", e, after)
			}
			if _, e := f.model.GetPublication(ctx, f.instance, "en-US"); !errors.Is(e, gorm.ErrRecordNotFound) {
				t.Fatalf("意外写入其他语种 %v", e)
			}
			active, _, e := fs.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, before.ActivePath)
			if e != nil || active.Hash != before.ArtifactHash {
				t.Fatalf("原访问面失效 %v", e)
			}
			for _, path := range paths {
				if path == before.ActivePath {
					continue
				}
				if st, err := fs.Inspect(path); err != nil || st.Kind != publish.PublicationNone {
					t.Fatalf("不应提前切换 %s %+v %v", path, st, err)
				}
			}
		})
	}
	failKey = ""
	if err := f.pres.RebuildInstance(ctx, f.instance); err != nil {
		t.Fatal(err)
	}
	if _, err := f.model.GetPublication(ctx, f.instance, "en-US"); err != nil {
		t.Fatalf("修复后未能复发 %v", err)
	}
}

func TestPresentationArtifactAuditWithoutExecutables(t *testing.T) {
	f := newMenuFenceWithRoutes(t, nil, presentationservice.WithPerformanceAudit(pipeline.CheckArtifact))
	enableDetailLocales(t, f)
	t.Setenv("PATH", t.TempDir())
	if err := f.pres.RebuildInstance(t.Context(), f.instance); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"zh-CN", "en-US"} {
		p, err := f.model.GetPublication(t.Context(), f.instance, lang)
		if err != nil || p.ArtifactHash == "" {
			t.Fatalf("%s 实际产物未发布 %v", lang, err)
		}
		active, _, err := sitePublicationStore(t, f.siteID).ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, p.ActivePath)
		if err != nil || active.Hash != p.ArtifactHash {
			t.Fatalf("%s 激活文件不匹配 %v", lang, err)
		}
	}
}
