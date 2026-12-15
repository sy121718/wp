package publish

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

type fakeStore struct {
	mu     sync.Mutex
	arts   map[string]*Artifact
	getErr error
}

func newFakeStore() *fakeStore { return &fakeStore{arts: map[string]*Artifact{}} }

func (s *fakeStore) PutArtifact(a *Artifact) (Locator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.arts[a.Hash] = a
	return ArtifactLocator(a.Hash), nil
}

func (s *fakeStore) GetArtifact(loc Locator) (*Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return nil, s.getErr
	}
	hash := strings.TrimPrefix(loc.Key, "artifacts/")
	a, ok := s.arts[hash]
	if !ok {
		return nil, errors.New("产物不存在: " + hash)
	}
	return a, nil
}

func (s *fakeStore) VerifyArtifact(loc Locator, expectedHash string) error {
	_, err := s.GetArtifact(loc)
	return err
}

func (s *fakeStore) DeleteArtifact(Locator, string) error       { return nil }
func (s *fakeStore) DeleteArtifactObject(Locator, string) error { return nil }
func (s *fakeStore) PutRedirect(*RedirectArtifact) (Locator, error) {
	return Locator{}, nil
}
func (s *fakeStore) GetRedirect(Locator) (*RedirectArtifact, error) {
	return nil, errors.New("未实现")
}
func (s *fakeStore) DeleteRedirect(Locator, string) error { return nil }

type fakePub struct {
	mu          sync.Mutex
	active      map[string]string
	activate    int
	deactive    int
	activateErr error
}

func newFakePub() *fakePub { return &fakePub{active: map[string]string{}} }

func (p *fakePub) Activate(path string, loc Locator) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.activateErr != nil {
		return p.activateErr
	}
	p.activate++
	p.active[path] = loc.Key
	return nil
}

func (p *fakePub) Deactivate(path string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deactive++
	delete(p.active, path)
	return nil
}

func (p *fakePub) Inspect(path string) (*PublicationState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h, ok := p.active[path]
	if !ok {
		return &PublicationState{Kind: PublicationNone}, nil
	}
	loc := Locator{Provider: "local", Key: h}
	return &PublicationState{Kind: PublicationPage, Locator: &loc}, nil
}

func newTestPublisher(compile CompileFn, guard PageGuardFunc) (*Publisher, *fakeStore, *fakePub) {
	store := newFakeStore()
	pub := newFakePub()
	return NewPublisher(store, pub, guard, WithCompile(compile)), store, pub
}

func TestCompileArtifactPackagesGuardFiles(t *testing.T) {
	guard := func(doc []byte, lang string) (map[string][]byte, *ManifestAccess, error) {
		if lang != "zh-CN" {
			t.Errorf("守卫解析语言应为 zh-CN，实际 %q", lang)
		}
		return map[string][]byte{
			GuardMetaFileName: []byte(`{"version":1,"type":"password"}`),
			GuardPageFileName: []byte("<html>guard</html>"),
		}, &ManifestAccess{Type: "password"}, nil
	}
	p, store, _ := newTestPublisher(func(_ context.Context, in BuildInput) ([]byte, error) {
		return []byte("<!DOCTYPE html><html><body>" + in.Lang + "</body></html>"), nil
	}, guard)
	a, err := p.CompileArtifact(context.Background(), BuildInput{
		PageID: "p1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(`{"settings":{"access":{"type":"password"}}}`),
	})
	if err != nil {
		t.Fatalf("编译封包失败: %v", err)
	}
	if _, ok := store.arts[a.Hash]; !ok {
		t.Fatal("产物未落盘")
	}
	if len(a.Entries["index.html"]) == 0 || len(a.Entries["manifest.json"]) == 0 {
		t.Fatalf("产物缺少 index.html / manifest.json: %v", a.Entries)
	}
	if len(a.Entries[GuardMetaFileName]) == 0 || len(a.Entries[GuardPageFileName]) == 0 {
		t.Fatalf("产物缺少守卫文件: %v", a.Entries)
	}
	if a.Manifest.Access == nil || a.Manifest.Access.Type != "password" {
		t.Fatalf("manifest 未记录 access: %+v", a.Manifest.Access)
	}
	if a.CanonicalPath != "/about" || a.Manifest.Lang != "zh-CN" {
		t.Fatalf("manifest 路径或语言不符: path=%q lang=%q", a.CanonicalPath, a.Manifest.Lang)
	}
}

func TestPackageArtifactRequiresGuardFnOnlyWhenDocPresent(t *testing.T) {
	store := newFakeStore()
	newManifest := func() *Manifest {
		return &Manifest{ManifestSchemaVersion: ManifestSchemaVersion, PageDocumentSchemaVersion: 1, CanonicalPath: "/plain", SourceID: "p1", SourceType: SourceTypePage}
	}
	if _, _, err := PackageArtifact(store, nil, PackageInput{HTML: []byte("<!DOCTYPE html><html></html>"), Manifest: newManifest()}); err != nil {
		t.Fatalf("无页面文档时不应要求守卫解析: %v", err)
	}
	if _, _, err := PackageArtifact(store, nil, PackageInput{HTML: []byte("<!DOCTYPE html><html></html>"), Manifest: newManifest(), GuardDocJSON: []byte(`{}`)}); err == nil {
		t.Fatal("有页面文档但未注入守卫解析必须显式失败")
	}
}

func TestCompileAndActivateSwitchesPath(t *testing.T) {
	p, _, pub := newTestPublisher(func(context.Context, BuildInput) ([]byte, error) {
		return []byte("<!DOCTYPE html><html><body>live</body></html>"), nil
	}, func([]byte, string) (map[string][]byte, *ManifestAccess, error) { return nil, nil, nil })
	a, err := p.CompileAndActivate(context.Background(), BuildInput{PageID: "p1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(`{}`)})
	if err != nil {
		t.Fatalf("编译激活失败: %v", err)
	}
	if pub.activate != 1 || pub.active["/about"] != ArtifactLocator(a.Hash).Key {
		t.Fatalf("激活未指向新产物: %+v", pub)
	}
}

func TestCompileAndActivateFailureLeavesFaceIntact(t *testing.T) {
	p, _, pub := newTestPublisher(func(context.Context, BuildInput) ([]byte, error) {
		return []byte("<!DOCTYPE html><html><body>live</body></html>"), nil
	}, func([]byte, string) (map[string][]byte, *ManifestAccess, error) { return nil, nil, nil })
	pub.activateErr = errors.New("磁盘满了")
	if _, err := p.CompileAndActivate(context.Background(), BuildInput{PageID: "p1", Lang: "zh-CN", Path: "/about", DocJSON: []byte(`{}`)}); err == nil {
		t.Fatal("激活失败必须返回错误")
	}
	if pub.active["/about"] != "" {
		t.Fatalf("激活失败后线上路径不应被改写: %+v", pub.active)
	}
}

func TestVerifyArtifactAtPathChecksCanonicalPath(t *testing.T) {
	store := newFakeStore()
	store.arts["h1"] = &Artifact{Hash: "h1", CanonicalPath: "/about"}
	p := NewPublisher(store, newFakePub(), nil)
	if err := p.VerifyArtifactAtPath("/about", "h1"); err != nil {
		t.Fatalf("路径一致应通过: %v", err)
	}
	if err := p.VerifyArtifactAtPath("/legacy", "h1"); err == nil {
		t.Fatal("路径不一致必须拒绝")
	}
	if err := p.VerifyArtifactAtPath("/about", "missing"); err == nil {
		t.Fatal("产物不存在必须拒绝")
	}
}

func TestConcurrentCompileSamePageIDDifferentLangsNoCrossTalk(t *testing.T) {
	store := newFakeStore()
	pub := newFakePub()
	p := NewPublisher(store, pub, func([]byte, string) (map[string][]byte, *ManifestAccess, error) { return nil, nil, nil },
		WithCompile(func(_ context.Context, in BuildInput) ([]byte, error) {
			return []byte("<!DOCTYPE html><html><body>" + in.Lang + ":" + in.Path + "</body></html>"), nil
		}))
	inputs := []BuildInput{
		{PageID: "same-page", Lang: "zh-CN", Path: "/zh-CN/about", DocJSON: []byte(`{"lang":"zh"}`)},
		{PageID: "same-page", Lang: "en-US", Path: "/en-US/about", DocJSON: []byte(`{"lang":"en"}`)},
	}
	results := make([]*Artifact, len(inputs))
	errs := make([]error, len(inputs))
	done := make(chan struct{})
	for i := range inputs {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			results[i], errs[i] = p.CompileAndActivate(context.Background(), inputs[i])
		}(i)
	}
	<-done
	<-done
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发构建 %d 失败: %v", i, err)
		}
	}
	if results[0].Hash == results[1].Hash {
		t.Fatal("双语种产物 hash 不应相同")
	}
	for i, in := range inputs {
		loc := ArtifactLocator(results[i].Hash)
		if pub.active[in.Path] != loc.Key {
			t.Errorf("%s 激活指向错误: %q", in.Path, pub.active[in.Path])
		}
		if !strings.Contains(string(results[i].Entries["index.html"]), in.Lang+":"+in.Path) {
			t.Errorf("%s 产物内容串扰: %s", in.Path, results[i].Entries["index.html"])
		}
	}
}
