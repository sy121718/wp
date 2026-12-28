package feature

import (
	"archive/zip"
	"bytes"
	"context"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/google/uuid"
	skillcontract "go_wp/internal/module/skill/contract"
	skilldto "go_wp/internal/module/skill/dto"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/facing"
	"go_wp/public/test/support"
)

type repositoryProjects []skilldto.ProjectOption

func (p repositoryProjects) ListProjectOptions(context.Context) ([]skilldto.ProjectOption, error) {
	return p, nil
}

func repositoryUpload(t *testing.T, duration string) []*multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("archive", "test.zip")
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(file)
	for name, data := range map[string]string{"SKILL.md": "---\nname: ui-design\ndescription: design\n---\n# UI", "data/motion.csv": "Category,Duration\nHover," + duration, "scripts/import.py": "do not run"} {
		f, err := w.Create("design-main/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	mf, err := multipart.NewReader(&body, form.Boundary()).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mf.RemoveAll() })
	return mf.File["archive"]
}

func TestRepositoryProjectLifecycle(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	a, b := uuid.NewString(), uuid.NewString()
	seedProject(t, db, a, "A")
	seedProject(t, db, b, "B")
	ctx := context.Background()
	svc := skillservice.New(db, nil, repositoryProjects{{ID: a}, {ID: b}})
	req := &skilldto.RepositoryPreviewReq{Project: a, Repository: "https://github.com/example/design", Archive: repositoryUpload(t, "180ms")}
	forbidden := skillservice.New(db, nil, repositoryProjects{{ID: b}})
	if _, err := forbidden.PreviewRepository(ctx, req, 7); repoStatus(err) != 403 {
		t.Fatalf("跨工程预览 %v", err)
	}
	preview, err := svc.PreviewRepository(ctx, req, 7)
	if err != nil || len(preview.Samples) == 0 || !preview.Offline || len(preview.Unsupported) != 1 {
		t.Fatal(preview, err)
	}
	key := preview.Skill
	get := func(project string) *skilldto.SkillRow {
		page, err := svc.Page(ctx, project)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range page.Skills {
			if row.Key == key {
				return &row
			}
		}
		return nil
	}
	if get(a) != nil || get(b) != nil {
		t.Fatal("未确认已经可用")
	}
	cmd := &skilldto.RepositoryActivateReq{Project: a, Skill: key, Version: preview.Version}
	if err := svc.ActivateRepository(ctx, cmd, 8, false); repoStatus(err) != 409 {
		t.Fatal(err)
	}
	cmd.Project = b
	if err := svc.ActivateRepository(ctx, cmd, 7, false); repoStatus(err) != 409 {
		t.Fatal(err)
	}
	cmd.Project = a
	if err := svc.ActivateRepository(ctx, cmd, 7, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.ActivateRepository(ctx, cmd, 7, false); repoStatus(err) != 409 {
		t.Fatal(err)
	}
	if get(a) == nil || !get(a).Enabled || get(b) != nil {
		t.Fatal("工程串包")
	}
	run := func(want string) {
		got, err := svc.RunForJob(ctx, skillcontract.RunRequest{ProjectID: a, SkillKey: key, Params: `{"query":"悬停动效"}`, ActorID: 7})
		if err != nil || !bytes.Contains(got.Result, []byte(want)) || !bytes.Contains(got.Result, []byte("motion.csv#2")) {
			t.Fatal(got, err)
		}
	}
	run("180ms")
	for _, denied := range []*skillservice.Service{forbidden, skillservice.New(db, nil, nil)} {
		if _, err := denied.RunForJob(ctx, skillcontract.RunRequest{ProjectID: a, SkillKey: key, Params: "hover", ActorID: 7}); repoStatus(err) != 403 {
			t.Fatalf("后台任务不能绕过仓库的工程目录授权 %v", err)
		}
	}
	if _, err = svc.Run(ctx, &skilldto.SkillRunReq{Project: b, Skill: key, Params: "hover"}, 7); repoStatus(err) != 404 {
		t.Fatal(err)
	}
	req.Archive = repositoryUpload(t, "250ms")
	next, err := svc.PreviewRepository(ctx, req, 7)
	if err != nil || next.Skill != key || next.Hash == preview.Hash {
		t.Fatal(next, err)
	}
	cmd.Version = next.Version
	if err = svc.ActivateRepository(ctx, cmd, 7, false); err != nil {
		t.Fatal(err)
	}
	run("250ms")
	row := get(a)
	if len(row.History) != 1 || !strings.HasPrefix(row.Hash, row.Version) {
		t.Fatal(row)
	}
	cmd.Version = row.History[0].Version
	cmd.Generation = row.Generation
	if err = svc.Toggle(ctx, &skilldto.SkillToggleReq{Project: a, Skill: key, Enabled: "false"}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Run(ctx, &skilldto.SkillRunReq{Project: a, Skill: key, Params: "hover"}, 7); repoStatus(err) != 409 {
		t.Fatal(err)
	}
	if err = svc.ActivateRepository(ctx, cmd, 7, true); repoStatus(err) != 409 {
		t.Fatal(err)
	}
	cmd.Generation = get(a).Generation
	if err = svc.ActivateRepository(ctx, cmd, 7, true); err != nil {
		t.Fatal(err)
	}
	if get(a).Enabled {
		t.Fatal("回退误启用")
	}
	if err = svc.Toggle(ctx, &skilldto.SkillToggleReq{Project: a, Skill: key, Enabled: "true"}); err != nil {
		t.Fatal(err)
	}
	run("180ms")
}
func repoStatus(err error) int { s, _ := facing.StatusOf(err); return s }
