package unit

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	pipeline "go_wp/internal/builder/publish"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/storage/upload"
)

func TestPublishedArticleCoverBatch(t *testing.T) {
	db, svc := newMediaUnitService(t)
	tmp := initVariantUploadForTest(t)
	for _, file := range []string{"one.jpg", "two.jpg"} {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 1600, 900)), nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmp, file), buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		id := seedVariantAttachmentNamed(t, db, file, file, "image", "image/jpeg")
		if _, err := svc.GenerateVariants(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	var queries int
	if err := db.Callback().Query().Before("gorm:query").Register("article:count", func(*gorm.DB) { queries++ }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Callback().Query().Remove("article:count"); err != nil {
			t.Error(err)
		}
	})
	absolute := upload.StorageURL("one.jpg") + "?v=1"
	urls := []string{"/storage/one.jpg", "/storage/two.jpg", absolute, "/storage/missing.png", "https://outside.test/storage/one.jpg"}
	refs, err := svc.ProbeImageVariantsBatch(t.Context(), urls)
	if err != nil {
		t.Fatal(err)
	}
	if queries != 2 || len(refs) != 3 || len(refs[urls[0]]) != 3 || len(refs[urls[1]]) != 3 || len(refs[absolute]) != 3 || refs[urls[0]][0].URL != refs[absolute][0].URL || refs[urls[0]][0].URL == refs[urls[1]][0].URL {
		t.Fatalf("批量读取查询数 %d，候选 %v", queries, refs)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	opts, err := pipeline.SiteCompileOptions(pipeline.SiteCompilePorts{MediaProbe: svc.ProbeImageVariants, MediaBatchProbe: svc.ProbeImageVariantsBatch}, pipeline.SiteCompileParams{Ctx: t.Context()})
	if err != nil {
		t.Fatal(err)
	}
	page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"list","type":"core.articleList","props":{"staticItems":[{"title":"第一篇","featuredImage":"/storage/one.jpg"},{"title":"第二篇","featuredImage":"/storage/two.jpg"},{"title":"重复图","featuredImage":"/storage/one.jpg"},{"title":"外站","featuredImage":"https://outside.test/storage/one.jpg"}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	queries = 0
	out, err := builder.Compile(page, append(opts, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish))...)
	if err != nil {
		t.Fatal(err)
	}
	if queries != 2 || strings.Count(out.HTML, `fetchpriority="high"`) != 1 || strings.Count(out.HTML, `loading="lazy"`) != 3 || strings.Count(out.HTML, `srcset="`) != 3 || strings.Count(out.HTML, `width="1600" height="900"`) != 3 || strings.Count(out.HTML, " 768w") != 3 {
		t.Fatalf("批量编译查询数 %d，结果 %s", queries, out.HTML)
	}
}
