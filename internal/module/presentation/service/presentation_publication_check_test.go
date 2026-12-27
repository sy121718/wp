package presentationservice

import (
	"context"
	"testing"

	"github.com/google/uuid"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationmodel "go_wp/internal/module/presentation/model"
	"go_wp/pkg/publish"
)

func TestCheckDetailPublication(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	s := &Service{store: &publish.LocalStore{Root: publish.DefaultArtifactRoot()}, pathLock: publish.NewProcessPathLocker()}
	pub, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), "a")
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	sample := presentationmodel.DetailPublicationRow{SiteID: "a", Lang: "zh-CN", InstanceID: "i", ArtifactID: &id, ActivePath: "/goods"}
	activate := func(guard bool) presentationmodel.DetailPublicationRow {
		t.Helper()
		row := sample
		m := &publish.Manifest{SourceID: row.InstanceID, SourceType: publish.SourceTypePresentation, CanonicalPath: row.ActivePath, Lang: row.Lang, References: &publish.ReferenceSnapshot{ProjectID: "p"}}
		var extra map[string][]byte
		if guard {
			m.Access = &publish.ManifestAccess{Type: "password"}
			extra = map[string][]byte{publish.GuardMetaFileName: []byte(`{"type":"password","version":1}`)}
		}
		a, err := publish.NewArtifactWithEntries([]byte("页面"), m, extra)
		if err != nil {
			t.Fatal(err)
		}
		loc, err := s.store.PutArtifact(a)
		if err != nil {
			t.Fatal(err)
		}
		if err = pub.Activate(row.ActivePath, loc); err != nil {
			t.Fatal(err)
		}
		row.ArtifactHash = a.Hash
		row.StoredHash = &a.Hash
		return row
	}
	check := func(row presentationmodel.DetailPublicationRow, want, path string) {
		t.Helper()
		state, got := s.checkDetailPublication(context.Background(), "p", row)
		if state != want || got != path {
			t.Fatalf("核验结果 %q %q，预期 %q %q", state, got, want, path)
		}
	}
	original := activate(false)
	check(original, "active", "/goods")
	row := original
	row.Stale = true
	check(row, "stale", "/goods")
	row = original
	row.PathPending = true
	check(row, "missing", "")
	row = original
	row.InstanceID = "other"
	check(row, "mismatch", "")
	row = original
	row.Lang = "fr-FR"
	check(row, "mismatch", "")
	row = original
	row.SiteID = "b"
	check(row, "mismatch", "")
	row = original
	row.ActivePath = "//foreign"
	check(row, "mismatch", "")
	row = original
	row.StoredHash = nil
	check(row, "mismatch", "")
	guarded := activate(true)
	check(guarded, "guarded", "/goods")
	check(original, "mismatch", "")
	s.pathLock = nil
	check(guarded, "unknown", "")
}

func TestCheckEntityPublicationsBounds(t *testing.T) {
	s := &Service{}
	target := presentationcontract.PublicationTarget{SiteID: uuid.NewString(), Lang: "zh-CN"}
	for _, targets := range [][]presentationcontract.PublicationTarget{
		{target, target}, {{SiteID: "../a", Lang: target.Lang}}, {{SiteID: target.SiteID}},
		make([]presentationcontract.PublicationTarget, presentationcontract.MaxPublicationTargets+1),
	} {
		if got, err := s.CheckEntityPublications(context.Background(), uuid.NewString(), "product", uuid.NewString(), targets); err == nil || got != nil {
			t.Fatalf("应拒绝无效批次 %v", targets)
		}
	}
}
