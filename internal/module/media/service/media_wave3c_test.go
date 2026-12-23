package mediaservice

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/storage/upload"
)

type stubReadmeRenderer struct{}

func (stubReadmeRenderer) VariantReadme(dirName, status, _ string) (string, error) {
	return "README:" + dirName + ":" + status, nil
}

func (stubReadmeRenderer) OriginalReadme(kind, _ string) (string, error) {
	return "ORIG:" + kind, nil
}

// BUG-071：单个反斜杠必须被替换，防止 ZIP 导出出现 Zip Slip 路径。
func TestSanitizeZipNameFiltersSingleBackslash(t *testing.T) {
	cases := map[string]string{
		`..\..\etc\passwd`: `.._.._etc_passwd`,
		`a\b/c.jpg`:        `a_b_c.jpg`,
		`a\\b.png`:         `a__b.png`,
		`..`:               `file`,
		`.`:                `file`,
	}
	for in, want := range cases {
		got := sanitizeZipName(in)
		if got != want {
			t.Errorf("sanitizeZipName(%q) = %q, want %q", in, got, want)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Errorf("sanitizeZipName(%q) still contains path separator: %q", in, got)
		}
	}
}

// BUG-075：库中已有环时 isDescendant 必须靠 visited 去重终止，不得死循环。
func TestIsDescendantTerminatesOnCycle(t *testing.T) {
	all := []mediamodel.FileCategoryEntity{
		{ID: 1, ParentID: 2},
		{ID: 2, ParentID: 1},
		{ID: 3, ParentID: 2},
	}
	if !isDescendant(all, 1, 3) {
		t.Fatal("期望 3 是 1 的后代")
	}
	if isDescendant(all, 1, 999) {
		t.Fatal("不存在的节点 999 不应判定为后代")
	}
}

// BUG-285：AVIF 不纳入变体生成；宽限期内的 pending/processing 视为在途任务不误重投。
func TestVariantEligibilityAndBackfillInFlightGrace(t *testing.T) {
	if variantEligible("image", "photo.avif") {
		t.Fatal(".avif 不应参与变体生成")
	}
	if variantEligible("image", "photo.AVIF") {
		t.Fatal(".AVIF 不应参与变体生成")
	}
	if !variantEligible("image", "photo.jpg") {
		t.Fatal(".jpg 应参与变体生成")
	}

	now := time.Now()
	recent := now.Add(-2 * time.Minute)
	stale := now.Add(-30 * time.Minute)

	makeRows := func(status string, updated time.Time) []mediamodel.MediaVariantEntity {
		rows := make([]mediamodel.MediaVariantEntity, 0, len(mediamodel.VariantTypes()))
		for i, vt := range mediamodel.VariantTypes() {
			row := mediamodel.MediaVariantEntity{VariantType: vt, Status: mediamodel.VariantStatusReady}
			if i == 0 {
				row.Status = status
				u := updated
				row.UpdateTime = &u
			}
			rows = append(rows, row)
		}
		return rows
	}

	if got := variantBackfillReasonAt(makeRows(mediamodel.VariantStatusPending, recent), now); got != "" {
		t.Fatalf("宽限期内的 pending 变体不应重投，实际: %q", got)
	}
	if got := variantBackfillReasonAt(makeRows(mediamodel.VariantStatusProcessing, recent), now); got != "" {
		t.Fatalf("宽限期内的 processing 变体不应重投，实际: %q", got)
	}
	if got := variantBackfillReasonAt(makeRows(mediamodel.VariantStatusPending, stale), now); got == "" {
		t.Fatal("超时卡住的 pending 变体应触发补偿")
	}
	if got := variantBackfillReasonAt(makeRows(mediamodel.VariantStatusFailed, recent), now); got == "" {
		t.Fatal("failed 变体应触发补偿")
	}
}

// BUG-288：客户端上传校验拒绝必须映射到 400/413，仅真实存储/IO 错误报 500。
func TestClassifyUploadErrorStatus(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{errors.New("上传文件大小超限: max=10 current=20"), http.StatusRequestEntityTooLarge},
		{errors.New("上传文件为空"), http.StatusBadRequest},
		{errors.New("上传扩展名不允许: .exe"), http.StatusBadRequest},
		{errors.New("上传 MIME 类型不允许: 声明=image/png 实际=text/html"), http.StatusBadRequest},
		{errors.New("上传内容被拒绝（疑似 php 脚本文件）"), http.StatusBadRequest},
		{errors.New("disk full"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		mapped := classifyUploadError(tc.err)
		status, ok := facing.StatusOf(mapped)
		if !ok || status != tc.want {
			t.Errorf("classifyUploadError(%q) status=%d ok=%v, want %d", tc.err, status, ok, tc.want)
		}
	}
}

// BUG-290：MIME 必须去参数、转小写并截断至数据库列宽 100。
func TestNormalizeContentMIME(t *testing.T) {
	if got := normalizeContentMIME(" Image/PNG; charset=binary "); got != "image/png" {
		t.Fatalf("got=%q want=image/png", got)
	}
	long := "application/" + strings.Repeat("x", 150)
	if got := normalizeContentMIME(long); len(got) != maxMIMETypeLen {
		t.Fatalf("len=%d want=%d", len(got), maxMIMETypeLen)
	}
}

// BUG-459：ready 变体在磁盘缺失时，ZIP 必须写入 README.txt 而非把报错写进 .jpg/.webp。
func TestAppendAttachmentEntriesSkipsMissingReadyVariantFile(t *testing.T) {
	tmp := t.TempDir()
	if err := upload.Init(upload.Config{BaseURL: "https://media.example.test", DefaultProvider: "local", LocalDir: tmp}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upload.Close() })

	origKey := "1.jpg"
	if err := os.WriteFile(filepath.Join(tmp, origKey), []byte("orig-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := &Service{readme: stubReadmeRenderer{}}
	att := &mediamodel.AttachmentEntity{
		ID:          1,
		FileName:    "hero.jpg",
		FilePath:    origKey,
		StorageType: "local",
	}
	plan := &mediadto.DownloadPlan{}
	preloaded := []mediamodel.MediaVariantEntity{
		{
			AttachmentID: 1,
			VariantType:  mediamodel.VariantTypeThumb,
			FilePath:     "1_thumb-1-abcdef12.jpg",
			Status:       mediamodel.VariantStatusReady,
		},
	}
	if err := svc.appendAttachmentEntries(context.Background(), plan, att, "", "zh-CN", preloaded); err != nil {
		t.Fatalf("appendAttachmentEntries failed: %v", err)
	}
	foundThumbReadme := false
	for _, e := range plan.Entries {
		if e.Name == "thumb/1_thumb-1-abcdef12.jpg" {
			t.Fatalf("缺失文件的 ready 变体不得以图片路径入包: %+v", e)
		}
		if e.Name == "thumb/README.txt" && strings.Contains(e.Content, "README:thumb:"+mediamodel.VariantStatusFailed) {
			foundThumbReadme = true
		}
	}
	if !foundThumbReadme {
		t.Fatalf("缺失文件的 ready 变体应生成 thumb/README.txt，实际: %+v", plan.Entries)
	}
	// 确认枚举错误状态声明
	if s := mediaenums.StatusOf(mediaenums.ErrReplaceMD5Duplicated); s != http.StatusConflict {
		t.Fatalf("ErrReplaceMD5Duplicated status=%d want=409", s)
	}
}
