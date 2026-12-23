package publish

import (
	"sync"
	"testing"
)

func TestPublicationChangeObserverOnActivateAndDeactivate(t *testing.T) {
	root := t.TempDir()
	store := &LocalStore{Root: root}
	pub, err := PublicationStoreForSpace(root, "site-abc")
	if err != nil {
		t.Fatalf("PublicationStoreForSpace: %v", err)
	}

	var mu sync.Mutex
	type evt struct {
		space string
		paths []string
	}
	var events []evt
	unreg := RegisterChangeObserver(func(spaceID string, paths []string) {
		mu.Lock()
		events = append(events, evt{space: spaceID, paths: append([]string(nil), paths...)})
		mu.Unlock()
	})
	defer unreg()

	art, err := NewArtifact([]byte("<html>ok</html>"), &Manifest{
		ManifestSchemaVersion: ManifestSchemaVersion,
		SourceID:              "page-1",
		SourceType:            SourceTypePage,
		CanonicalPath:         "/hello",
		Lang:                  "zh-CN",
	})
	if err != nil {
		t.Fatalf("NewArtifact: %v", err)
	}
	loc, err := store.PutArtifact(art)
	if err != nil {
		t.Fatalf("PutArtifact: %v", err)
	}
	if err := pub.Activate("/hello", loc); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if err := pub.Deactivate("/hello"); err != nil {
		t.Fatalf("Deactivate: %v", err)
	}

	unreg()
	if err := pub.Activate("/hello", loc); err != nil {
		t.Fatalf("Activate after unreg: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 2 {
		t.Fatalf("期望注销前收到 2 次通知，实际 %d: %+v", len(events), events)
	}
	for i, e := range events {
		if e.space != "site-abc" || len(e.paths) != 1 || e.paths[0] != "/hello" {
			t.Fatalf("event[%d] 不符: %+v", i, e)
		}
	}
}
