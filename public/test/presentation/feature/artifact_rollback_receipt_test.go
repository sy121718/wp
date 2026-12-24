package feature

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	presentationdto "go_wp/internal/module/presentation/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubmodel "go_wp/internal/module/publication/model"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/publish"
)

func publishRollbackVersion(t *testing.T, f *menuFenceFixture, name string) *presentationmodel.PublicationEntity {
	t.Helper()
	doc := fmt.Sprintf(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h","type":"core.heading","props":{"text":%q,"tag":"h2"}}]}`, name)
	_, err := f.pres.SaveOverrideDocument(t.Context(), &presentationdto.SaveOverrideReq{
		ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(doc), ConfirmDetach: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := f.model.GetPublication(t.Context(), f.instance, "zh-CN")
	if err != nil || row.ArtifactID == nil || row.ReceiptID == nil {
		t.Fatalf("缺少发布前驱: %+v, %v", row, err)
	}
	return row
}

func lastRollbackReceipt(t *testing.T, f *menuFenceFixture) (id, state string) {
	t.Helper()
	var row pubmodel.ReceiptEntity
	if err := f.db.Where("source_id = ? AND action = ?", f.instance, pubcontract.ReceiptActionRollback).Last(&row).Error; err != nil {
		t.Fatal(err)
	}
	return strconv.FormatInt(row.ID, 10), row.ReceiptState
}

// 独立断言访问面、路由、语言账本和实例双指针；提交失败的窗口允许 FS 与 DB 各指一版。
func assertRollbackState(t *testing.T, f *menuFenceFixture, want *presentationmodel.PublicationEntity, receiptID, fsHash string) {
	t.Helper()
	ctx := t.Context()
	entry, err := f.model.GetPublication(ctx, f.instance, want.Lang)
	if err != nil || entry.ReceiptID == nil || *entry.ReceiptID != receiptID || entry.ArtifactID == nil ||
		*entry.ArtifactID != *want.ArtifactID || entry.ArtifactHash != want.ArtifactHash || entry.ActivePath != want.ActivePath {
		t.Fatalf("语言账本应为 %s/%s: %+v, %v", want.ArtifactHash, receiptID, entry, err)
	}
	inst, err := f.model.GetInstance(ctx, f.projectID, f.instance)
	if err != nil || inst.Stale || inst.ActiveArtifactID == nil || *inst.ActiveArtifactID != *want.ArtifactID ||
		inst.StagedArtifactID == nil || *inst.StagedArtifactID != *want.ArtifactID {
		t.Fatalf("实例主、暂存指针应为 %s 且不触发重建: %+v, %v", *want.ArtifactID, inst, err)
	}
	route, err := pubservice.NewService(f.db).Model().GetRouteForSite(ctx, f.projectID, f.siteID, want.ActivePath)
	if err != nil || route.ArtifactID == nil || *route.ArtifactID != *want.ArtifactID || route.PresentationID == nil || *route.PresentationID != f.instance || route.RouteKind != pubmodel.RouteActive {
		t.Fatalf("路由应由本实例的 %s 占有: %+v, %v", *want.ArtifactID, route, err)
	}
	fs := sitePublicationStore(t, f.siteID)
	st, err := fs.Inspect(want.ActivePath)
	if err != nil || st.Kind != publish.PublicationPage || st.Locator == nil || *st.Locator != publish.ArtifactLocator(fsHash) {
		t.Fatalf("FS 应指向 %s: %+v, %v", fsHash, st, err)
	}
}

// 只在夹具的临时数据库制造 COMMIT 失败，路由/账本语句和实际 symlink 切换都已执行。
func failRollbackCommit(t *testing.T, f *menuFenceFixture, target, from *presentationmodel.PublicationEntity) string {
	t.Helper()
	if err := f.db.Exec(`CREATE FUNCTION reject_rollback_commit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'injected rollback commit failure'; END $$;
		CREATE CONSTRAINT TRIGGER reject_rollback_commit AFTER INSERT OR UPDATE ON presentation_publications
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_rollback_commit()`).Error; err != nil {
		t.Fatal(err)
	}
	_, err := f.pres.RollbackArtifact(t.Context(), &presentationdto.RollbackArtifactReq{
		ProjectID: f.projectID, InstanceID: f.instance, TargetHash: target.ArtifactHash,
	})
	if err == nil || !strings.Contains(err.Error(), "injected rollback commit failure") {
		t.Fatalf("应在事务提交时失败: %v", err)
	}
	if err := f.db.Exec("DROP TRIGGER reject_rollback_commit ON presentation_publications").Error; err != nil {
		t.Fatal(err)
	}
	id, state := lastRollbackReceipt(t, f)
	if state != pubmodel.ReceiptPending {
		t.Fatalf("FS 切换后提交失败必须保留 pending: %s", state)
	}
	assertRollbackState(t, f, from, *from.ReceiptID, target.ArtifactHash)
	return id
}

type pausedRollbackReceipt struct {
	pubcontract.PublicationService
	ready  chan string
	resume chan struct{}
}

func (r *pausedRollbackReceipt) BeginPublishReceipt(ctx context.Context, req *pubcontract.BeginPublishReceiptReq) (string, error) {
	id, err := r.PublicationService.BeginPublishReceipt(ctx, req)
	if err == nil && req.Action == pubcontract.ReceiptActionRollback {
		r.ready <- id
		select {
		case <-r.resume:
		case <-ctx.Done():
			return id, ctx.Err()
		}
	}
	return id, err
}

func TestArtifactRollbackInFlightReceiptStaysPending(t *testing.T) {
	f := newMenuFenceFixture(t)
	target, from := publishRollbackVersion(t, f, "目标"), publishRollbackVersion(t, f, "前驱")
	gate := &pausedRollbackReceipt{pubservice.NewService(f.db), make(chan string, 1), make(chan struct{})}
	fg := presentationservice.NewService(f.db, nil, nil, projectservice.NewService(f.db), nil, gate)
	// 两个服务不共用内存锁，模拟另一进程的收敛任务。
	fg.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, err := fg.RollbackArtifact(ctx, &presentationdto.RollbackArtifactReq{ProjectID: f.projectID, InstanceID: f.instance, TargetHash: target.ArtifactHash})
		finished <- err
	}()
	var id string
	select {
	case id = <-gate.ready:
	case err := <-finished:
		t.Fatalf("前台未登记回执: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	probe, stopProbe := context.WithTimeout(ctx, 300*time.Millisecond)
	n, probeErr := f.pres.ConvergePendingReceipts(probe)
	stopProbe()
	_, state := lastRollbackReceipt(t, f)
	assertRollbackState(t, f, from, *from.ReceiptID, from.ArtifactHash)
	close(gate.resume)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if n != 0 || state != pubmodel.ReceiptPending || (probeErr != nil && !errors.Is(probeErr, context.DeadlineExceeded)) {
		t.Fatalf("后台应等待在途请求，不得抢先结案: n=%d state=%s err=%v", n, state, probeErr)
	}
	if _, state = lastRollbackReceipt(t, f); state != pubmodel.ReceiptCommitted {
		t.Fatalf("前台成功切换后回执应提交: %s", state)
	}
	assertRollbackState(t, f, target, id, target.ArtifactHash)
}

func TestArtifactRollbackRecoversAfterCommitFailure(t *testing.T) {
	f := newMenuFenceFixture(t)
	target, from := publishRollbackVersion(t, f, "目标"), publishRollbackVersion(t, f, "前驱")
	id := failRollbackCommit(t, f, target, from)
	for _, want := range []int{1, 0} {
		if n, err := f.pres.ConvergePendingReceipts(t.Context()); err != nil || n != want {
			t.Fatalf("收敛条数应为 %d: %d, %v", want, n, err)
		}
		assertRollbackState(t, f, target, id, target.ArtifactHash)
	}
	if _, state := lastRollbackReceipt(t, f); state != pubmodel.ReceiptCommitted {
		t.Fatalf("已补齐前驱账本、路由与主指针应提交回执: %s", state)
	}
}

func TestArtifactRollbackDoesNotReplaceLaterPublishOfSameArtifact(t *testing.T) {
	f := newMenuFenceFixture(t)
	target, from := publishRollbackVersion(t, f, "目标"), publishRollbackVersion(t, f, "前驱")
	id := failRollbackCommit(t, f, target, from)
	later := publishRollbackVersion(t, f, "目标")
	if *later.ArtifactID != *target.ArtifactID || *later.ReceiptID == id {
		t.Fatal("前置不成立：真实后续发布必须复用同一产物，持有不同成功回执")
	}
	if n, err := f.pres.ConvergePendingReceipts(t.Context()); err != nil || n != 1 {
		t.Fatalf("处理被取代的回执: n=%d, %v", n, err)
	}
	assertRollbackState(t, f, later, *later.ReceiptID, later.ArtifactHash)
	if _, state := lastRollbackReceipt(t, f); state != pubmodel.ReceiptRolledBack {
		t.Fatalf("旧回执不得冒认后来发布的成功: %s", state)
	}
}

func TestArtifactRollbackDoesNotFollowInstanceToAnotherProject(t *testing.T) {
	f := newMenuFenceFixture(t)
	target, from := publishRollbackVersion(t, f, "目标"), publishRollbackVersion(t, f, "前驱")
	failRollbackCommit(t, f, target, from)
	other, err := projectservice.NewService(f.db).Create(t.Context(), &projectdto.CreateReq{Name: "移交后的工程"})
	if err != nil {
		t.Fatal(err)
	}
	// 路由按实例与站点联合引用，移交前先撤掉原站点的路由归属。
	if err := pubservice.NewService(f.db).Model().DeleteRoutesByPresentation(t.Context(), f.projectID, f.instance); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&presentationmodel.InstanceEntity{}).Where("id = ?", f.instance).Updates(map[string]any{"project_id": other.ID, "site_id": defaultSiteIDForProject(t, f.db, other.ID)}).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := f.pres.ConvergePendingReceipts(t.Context()); err != nil || n != 1 {
		t.Fatalf("原工程的回执未结案: %d, %v", n, err)
	}
	row, err := f.model.GetPublication(t.Context(), f.instance, from.Lang)
	if err != nil || row.ReceiptID == nil || *row.ReceiptID != *from.ReceiptID || readActiveArtifact(t, f.db, f.instance) != *from.ArtifactID {
		t.Fatalf("旧回执推进了新工程的账本或主指针: %+v, %v", row, err)
	}
	paths, err := pubservice.NewService(f.db).ListActivePathsByPresentation(t.Context(), &pubcontract.ListActivePathsByPresentationReq{ProjectID: other.ID, PresentationID: f.instance})
	if err != nil || len(paths) != 0 {
		t.Fatalf("旧工程回执在新工程登记了路由: %v, %v", paths, err)
	}
	if _, state := lastRollbackReceipt(t, f); state != pubmodel.ReceiptRolledBack {
		t.Fatalf("原工程的回执不得跨工程结案为成功: %s", state)
	}
}

// 回执落盘但实例事务未开始时，崩溃留下的回执应在窗口到期后安全撤销。
// 即使暂停的原请求随后恢复，也不能拿已撤销的回执切换访问面。
func TestArtifactRollbackExpiredBeforeSwitch(t *testing.T) {
	f := newMenuFenceFixture(t)
	target, from := publishRollbackVersion(t, f, "待回滚"), publishRollbackVersion(t, f, "当前产物")
	gate := &pausedRollbackReceipt{pubservice.NewService(f.db), make(chan string, 1), make(chan struct{})}
	fg := presentationservice.NewService(f.db, nil, nil, projectservice.NewService(f.db), nil, gate)
	fg.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, err := fg.RollbackArtifact(ctx, &presentationdto.RollbackArtifactReq{ProjectID: f.projectID, InstanceID: f.instance, TargetHash: target.ArtifactHash})
		finished <- err
	}()
	var id string
	select {
	case id = <-gate.ready:
	case err := <-finished:
		t.Fatalf("前台未登记回执：%v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := f.db.Model(&pubmodel.ReceiptEntity{}).Where("id = ?", id).Update("create_time", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := f.pres.ConvergePendingReceipts(ctx); n != 1 || err != nil {
		t.Fatalf("过期未切换的回执应已撤销：%d %v", n, err)
	}
	if got, state := lastRollbackReceipt(t, f); got != id || state != pubmodel.ReceiptRolledBack {
		t.Fatalf("过期回执状态错误：%s %s", got, state)
	}
	close(gate.resume)
	if err := <-finished; err == nil {
		t.Fatal("已撤销的回执仍可用于切换")
	}
	assertRollbackState(t, f, from, *from.ReceiptID, from.ArtifactHash)
	if n, err := f.pres.ConvergePendingReceipts(ctx); n != 0 || err != nil {
		t.Fatalf("重复收敛仍有副作用：%d %v", n, err)
	}
}
