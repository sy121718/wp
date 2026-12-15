package publish

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

const (
	StateDraft = "draft"

	StateBuilding = "building"

	StateReady = "ready"

	StateFailed = "failed"

	StatePublished = "published"

	StateSuperseded = "superseded"
)

type BuildInput struct {
	PageID string

	Lang string

	Path string

	DocJSON []byte

	// Forms 由发布内核为本次严格编译建立，只登记实际输出的表单。
	Forms *FormRecorder

	Usage *CompileUsage

	Diagnostics *DiagnosticSink

	Plan *PublicationPlan
}

// NewCompileUsage 返回一份空的用量记录。
func NewCompileUsage() *CompileUsage { return &CompileUsage{} }

type CompileUsage struct {
	Menus map[string]bool

	// I18nKeys 是本次构建实际取过词的系统词条 key。
	// 逐 key 依赖让词条变更只失效真正引用它的页面（docs/i18n-l10n-upgrade.md §2 第 9 条）。
	I18nKeys map[string]bool

	// L10nEntities 是本次构建读过内容槽位的实体，键 "type:id"。
	L10nEntities map[string]bool

	Navigations map[string]bool

	Blocks map[string]bool

	ActionTargets map[string]map[string]bool

	siteLangs []string

	plan *PublicationPlan
}

// UseI18nKey 登记一次系统词条取词（pkg/builder/core 的 I18nKeyUsageRecorder）。
func (u *CompileUsage) UseI18nKey(key string) {
	if u == nil || key == "" {
		return
	}
	if u.I18nKeys == nil {
		u.I18nKeys = map[string]bool{}
	}
	u.I18nKeys[key] = true
}

// I18nKeyList 返回本次构建用到的词条 key，按字典序。
func (u *CompileUsage) I18nKeyList() []string {
	if u == nil || len(u.I18nKeys) == 0 {
		return nil
	}
	out := make([]string, 0, len(u.I18nKeys))
	for k := range u.I18nKeys {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// UseL10nEntity 登记一次内容槽位读取（pkg/builder/core 的 L10nUsageRecorder）。
func (u *CompileUsage) UseL10nEntity(entityType, entityID string) {
	if u == nil || entityType == "" || entityID == "" {
		return
	}
	if u.L10nEntities == nil {
		u.L10nEntities = map[string]bool{}
	}
	u.L10nEntities[entityType+":"+entityID] = true
}

// L10nEntityList 返回本次构建读过槽位的实体，按 type:id 字典序。
func (u *CompileUsage) L10nEntityList() []DepKey {
	if u == nil || len(u.L10nEntities) == 0 {
		return nil
	}
	out := make([]DepKey, 0, len(u.L10nEntities))
	for k := range u.L10nEntities {
		entityType, entityID, ok := strings.Cut(k, ":")
		if !ok || entityType == "" || entityID == "" {
			continue
		}
		out = append(out, L10nKey(entityType, entityID))
	}
	slices.SortStableFunc(out, func(a, b DepKey) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func (u *CompileUsage) UseMenu(kind string) {
	if u == nil || kind == "" {
		return
	}
	if u.Menus == nil {
		u.Menus = map[string]bool{}
	}
	u.Menus[kind] = true
}

func (u *CompileUsage) UseNavigation(navigationID string) {
	if u == nil || navigationID == "" {
		return
	}
	if u.Navigations == nil {
		u.Navigations = map[string]bool{}
	}
	u.Navigations[navigationID] = true
}

func (u *CompileUsage) UseBlock(blockID string) {
	if u == nil || blockID == "" {
		return
	}
	if u.Blocks == nil {
		u.Blocks = map[string]bool{}
	}
	u.Blocks[blockID] = true
}

func (u *CompileUsage) BlockList() []string {
	if u == nil || len(u.Blocks) == 0 {
		return nil
	}
	out := make([]string, 0, len(u.Blocks))
	for id := range u.Blocks {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (u *CompileUsage) NavigationList() []string {
	if u == nil || len(u.Navigations) == 0 {
		return nil
	}
	out := make([]string, 0, len(u.Navigations))
	for id := range u.Navigations {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (u *CompileUsage) MenuList() []string {
	if u == nil || len(u.Menus) == 0 {
		return nil
	}
	out := make([]string, 0, len(u.Menus))
	for kind := range u.Menus {
		out = append(out, kind)
	}
	sort.Strings(out)
	return out
}

func (u *CompileUsage) SetSiteLangs(langs []string) {
	if u == nil || len(langs) == 0 {
		return
	}
	u.siteLangs = append([]string(nil), langs...)
}

func (u *CompileUsage) SiteLangs() []string {
	if u == nil || len(u.siteLangs) == 0 {
		return nil
	}
	return append([]string(nil), u.siteLangs...)
}

func (u *CompileUsage) SetPublicationPlan(plan PublicationPlan) {
	if u == nil {
		return
	}
	n := plan.Normalize()
	if n.Empty() {
		return
	}
	cp := n
	u.plan = &cp
	if len(n.SiteLangs) > 0 {
		u.siteLangs = append([]string(nil), n.SiteLangs...)
	}
}

func (u *CompileUsage) PublicationPlan() *PublicationPlan {
	if u == nil || u.plan == nil {
		return nil
	}
	cp := u.plan.Normalize()
	return &cp
}

type compileUsageKey struct{}

func WithCompileUsage(ctx context.Context, u *CompileUsage) context.Context {
	if ctx == nil || u == nil {
		return ctx
	}
	return context.WithValue(ctx, compileUsageKey{}, u)
}

func CompileUsageFromContext(ctx context.Context) *CompileUsage {
	if ctx == nil {
		return nil
	}
	u, _ := ctx.Value(compileUsageKey{}).(*CompileUsage)
	return u
}

type CompileFn func(ctx context.Context, in BuildInput) (html []byte, err error)

type Option func(*Publisher)

func WithCompile(fn CompileFn) Option {
	return func(p *Publisher) { p.compile = fn }
}

type DependencyProvider func(ctx context.Context, in BuildInput) []Dependency

func WithDependencies(fn DependencyProvider) Option {
	return func(p *Publisher) { p.deps = fn }
}

type Publisher struct {
	store Store
	pub   PublicationStore

	paths   PublicationPathLocker
	compile CompileFn

	deps DependencyProvider

	guard PageGuardFunc
}

// DiagnosticSink 接收应用编译产生的降级事实。
//
// 发布内核只认这里的中立形状：构建器、模板与业务类型都不进入 pkg。
type DiagnosticSink struct {
	items []Diagnostic
}

// NewDiagnosticSink 返回一个空收集器。
func NewDiagnosticSink() *DiagnosticSink { return &DiagnosticSink{} }

// Add 追加一条诊断。
func (s *DiagnosticSink) Add(d Diagnostic) {
	if s == nil {
		return
	}
	s.items = append(s.items, d)
}

// Replace 用一批诊断覆盖当前内容（应用编译结束时一次性回填）。
func (s *DiagnosticSink) Replace(items []Diagnostic) {
	if s == nil {
		return
	}
	s.items = items
}

// Items 返回已收集的诊断。
func (s *DiagnosticSink) Items() []Diagnostic {
	if s == nil {
		return nil
	}
	return s.items
}

// PageGuardFunc 由应用提供：把页面文档解析成访问守卫文件与访问级别。
//
// 发布内核不 import 构建器与模板：页面文档的解析属于应用编译适配。
type PageGuardFunc func(docJSON []byte, lang string) (map[string][]byte, *ManifestAccess, error)

// NewPublisher 由应用装配方传入默认编译与页面守卫解析。
//
// 不内置任何编译实现：没有 CompileFn 或 PageGuardFunc 时，构建步骤显式失败，
// 不会悄悄用一份框架内的编译逻辑顶上。
//
// Publisher 是无状态的：版本、暂存与激活状态只以调用方的 PostgreSQL 行锁账本
// 与 publication_receipts 为准，进程内不保存任何跨调用的页面状态。
func NewPublisher(store Store, pub PublicationStore, guard PageGuardFunc, opts ...Option) *Publisher {
	p := &Publisher{
		store: store,
		pub:   pub,
		paths: DefaultPathLocker(),
		guard: guard,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func (p *Publisher) SetPublicationPathLocker(locker PublicationPathLocker) {
	p.paths = locker
}

func (p *Publisher) withPaths(paths []string, fn func() error) error {
	if fn == nil {
		return nil
	}
	return WithPathLock(p.paths, paths, fn)
}

func (p *Publisher) activatePath(path string, loc Locator) error {
	return p.withPaths([]string{path}, func() error {
		return p.pub.Activate(path, loc)
	})
}

func (p *Publisher) SetCompile(fn CompileFn) {
	if fn != nil {
		p.compile = fn
	}
}

// PackageInput 是中立产物封包输入：编译输出 + manifest + 页面文档（用于解析访问守卫）。
type PackageInput struct {
	HTML         []byte
	Manifest     *Manifest
	GuardDocJSON []byte
	GuardLang    string
}

// PackageArtifact 是无状态产物封包唯一入口：
// 接收编译输出与页面守卫元数据，自动生成 index.html / guard.json / guard.html / manifest.json
// 并落盘 ArtifactStore。手工 Page 与自动 PresentationInstance 共用同一份封包逻辑。
func PackageArtifact(store Store, guard PageGuardFunc, in PackageInput) (*Artifact, Locator, error) {
	if in.Manifest == nil {
		return nil, Locator{}, errors.New("产物封包缺少 manifest")
	}
	var guardFiles map[string][]byte
	if len(in.GuardDocJSON) > 0 {
		if guard == nil {
			return nil, Locator{}, errors.New("发布内核未注入页面守卫解析（装配缺陷）")
		}
		files, access, err := guard(in.GuardDocJSON, in.GuardLang)
		if err != nil {
			return nil, Locator{}, fmt.Errorf("页面访问设置解析失败: %w", err)
		}
		guardFiles = files
		in.Manifest.Access = access
	}
	a, err := NewArtifactWithEntries(in.HTML, in.Manifest, guardFiles)
	if err != nil {
		return nil, Locator{}, err
	}
	loc, err := store.PutArtifact(a)
	if err != nil {
		return nil, Locator{}, err
	}
	return a, loc, nil
}

// Package 用装配期注入的 Store 与守卫解析执行统一封包。
func (p *Publisher) Package(in PackageInput) (*Artifact, Locator, error) {
	return PackageArtifact(p.store, p.guard, in)
}

func freezeBuildLang(in BuildInput) BuildInput {
	if strings.TrimSpace(in.Lang) != "" {
		return in
	}
	if in.Plan == nil {
		return in
	}

	n := in.Plan.Normalize()
	if len(n.SiteLangs) > 0 {
		if n.DefaultLang == "" {
			n.DefaultLang = n.SiteLangs[0]
		}
		in.Lang = n.DefaultLang
		return in
	}
	in.Lang = strings.TrimSpace(n.DefaultLang)
	return in
}

// CompileArtifact 无状态编译并封包一个页面产物：编译输出与 guard 元数据经 Package 统一落盘。
func (p *Publisher) CompileArtifact(ctx context.Context, in BuildInput) (*Artifact, error) {
	in = freezeBuildLang(in)

	if p.compile == nil {
		return nil, errors.New("发布内核未注入编译函数（装配缺陷）")
	}
	m := &Manifest{
		ManifestSchemaVersion:     ManifestSchemaVersion,
		PageDocumentSchemaVersion: 1,
		CompilerVersion:           "internal-builder",
		SourceID:                  in.PageID,
		SourceType:                SourceTypePage,
		CanonicalPath:             in.Path,
		Lang:                      in.Lang,
		Dir:                       ManifestDirForLang(in.Lang),
		SourceHash:                SHA256(in.DocJSON),
		BuildInputHash:            SHA256(in.DocJSON),
	}
	in.Forms = m.FormRecorder()
	if in.Usage == nil {
		in.Usage = NewCompileUsage()
	}
	ctx = WithCompileUsage(ctx, in.Usage)
	html, err := p.compile(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("编译失败: %w", err)
	}

	m.SiteLangs = in.Usage.SiteLangs()
	if plan := in.Usage.PublicationPlan(); plan != nil {
		m.SiteDefaultLang = plan.DefaultLang
		m.References = plan.References.Clone()
	}
	if p.deps != nil {
		m.Dependencies = p.deps(ctx, in)
	}
	m.Diagnostics = in.Diagnostics.Items()

	a, _, err := p.Package(PackageInput{HTML: html, Manifest: m, GuardDocJSON: in.DocJSON, GuardLang: in.Lang})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// CompileAndActivate 无状态编译封包并在路径锁内激活指定路径（不做任何跨调用状态记录）。
func (p *Publisher) CompileAndActivate(ctx context.Context, in BuildInput) (*Artifact, error) {
	a, err := p.CompileArtifact(ctx, in)
	if err != nil {
		return nil, err
	}
	if err := p.activatePath(in.Path, ArtifactLocator(a.Hash)); err != nil {
		return nil, fmt.Errorf("激活失败（线上版本保持不变）: %w", err)
	}
	return a, nil
}

// RestoreArtifact 无状态重建并封包指定输入（用于产物恢复/对账）。
func (p *Publisher) RestoreArtifact(ctx context.Context, in BuildInput) (*Artifact, error) {
	if p.compile == nil {
		return nil, fmt.Errorf("编译函数未注入，无法重建产物")
	}
	return p.CompileArtifact(ctx, in)
}

func (p *Publisher) ArtifactExists(hash string) error {
	return p.store.VerifyArtifact(ArtifactLocator(hash), hash)
}

// VerifyArtifactAtPath 校验指定哈希的产物存在且规范路径与预期一致。
func (p *Publisher) VerifyArtifactAtPath(path, hash string) error {
	a, err := p.store.GetArtifact(ArtifactLocator(hash))
	if err != nil {
		return err
	}
	if a.CanonicalPath != path {
		return fmt.Errorf("暂存产物路径 %s 与当前页面路径 %s 不一致，请重新构建", a.CanonicalPath, path)
	}
	return nil
}
