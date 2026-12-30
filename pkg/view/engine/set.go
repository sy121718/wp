package engine

import (
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"text/template"
)

// Set is responsible to load, parse and cache templates.
// Every Jet template is associated with a Set.
type Set struct {
	loader          Loader
	cache           Cache
	entryCache      Cache                  // 可选的独立入口缓存，避免低频页面挤占共享依赖。
	loading         sync.Map               // 仅合并同一入口在首次访问时的并发编译。
	escapee         SafeWriter             // escapee to use at runtime
	globalsSnap     atomic.Pointer[VarMap] // 不可变全局词表快照：读路径无锁
	gmx             sync.Mutex             // 仅保护 AddGlobal 写路径的 copy-on-write
	extensions      []string
	developmentMode bool
	// dumpEnabled 控制模板内 `dump` 是否可见：默认关闭（Release 语义），
	// InDevelopmentMode 打开。见 Runtime.resolve 里的判定。
	dumpEnabled  bool
	leftDelim    string
	rightDelim   string
	leftComment  string
	rightComment string
	// hooks 是可选的渲染生命周期钩子（Resolve / BeforeRender / AfterRender），
	// 未注册时为 nil，对 Execute/ExecuteContext 零开销。
	hooks *RenderHooks
	// sugar 是编译期声明式组件标签注册表（不可变、按 Set 隔离）。
	sugar *SugarRegistry
}

// Option is the type of option functions that can be used in NewSet().
type Option func(*Set)

// NewSet returns a new Set relying on loader. NewSet panics if a nil Loader is passed.
func NewSet(loader Loader, opts ...Option) *Set {
	if loader == nil {
		panic(errors.New("jet: NewSet() must not be called with a nil loader"))
	}

	s := &Set{
		loader:  loader,
		cache:   &cache{},
		escapee: template.HTMLEscape,
		extensions: []string{
			"", // in case the path is given with the correct extension already
			".jet",
			".html.jet",
			".jet.html",
		},
	}
	emptyGlobals := VarMap{}
	s.globalsSnap.Store(&emptyGlobals)

	for _, opt := range opts {
		opt(s)
	}

	return s
}

// WithCache 替换模板缓存，容量与淘汰策略由传入的实现决定。
// 默认每个 Set 先进先出保留最多 2048 个成功加载的名称。InDevelopmentMode 跳过缓存。
func WithCache(c Cache) Option {
	if c == nil {
		panic(errors.New("jet: WithCache() must not be called with a nil cache"))
	}
	return func(s *Set) {
		s.cache = c
	}
}

// WithEntryCache 让 GetTemplate 只把新编译的入口写入 c。
// 继承、导入和 include 仍写入原缓存。两边都能读取已编译的同名模板。
func WithEntryCache(c Cache) Option {
	if c == nil {
		panic(errors.New("jet: WithEntryCache must not be called with a nil cache"))
	}
	return func(s *Set) {
		s.entryCache = c
	}
}

// WithSafeWriter returns an option function that sets the escaping function to use when executing
// templates. By default, Jet uses a writer that takes care of HTML escaping. Pass nil to disable escaping.
func WithSafeWriter(w SafeWriter) Option {
	return func(s *Set) {
		s.escapee = w
	}
}

// WithDelims returns an option function that sets the delimiters to the specified strings.
// Parsed templates will inherit the settings. Not setting them leaves them at the default: `{{` and `}}`.
func WithDelims(left, right string) Option {
	return func(s *Set) {
		s.leftDelim = left
		s.rightDelim = right
	}
}

// WithCommentDelims returns an option function that sets the comment delimiters to the specified strings.
// Parsed templates will inherit the settings. Not setting them leaves them at the default: `{*` and `*}`.
func WithCommentDelims(left, right string) Option {
	return func(s *Set) {
		s.leftComment = left
		s.rightComment = right
	}
}

// WithTemplateNameExtensions returns an option function that sets the extensions to try when looking
// up template names in the cache or loader. Default extensions are `""` (no extension), `".jet"`,
// `".html.jet"`, `".jet.html"`. Extensions will be tried in the order they are defined in the slice.
// WithTemplateNameExtensions panics when you pass in a nil or empty slice.
func WithTemplateNameExtensions(extensions []string) Option {
	if len(extensions) == 0 {
		panic(errors.New("jet: WithTemplateNameExtensions() must not be called with a nil or empty slice of extensions"))
	}
	return func(s *Set) {
		s.extensions = extensions
	}
}

// InDevelopmentMode returns an option function that toggles development mode on, meaning the cache will
// always be bypassed and every template lookup will go to the loader.
func InDevelopmentMode() Option {
	return DevelopmentMode(true)
}

// WithSugarRegistry 为当前 Set 配置不可变的编译期声明式组件注册表。
// 不同 Set 之间完全隔离，不依赖可变全局状态。
func WithSugarRegistry(reg *SugarRegistry) Option {
	return func(s *Set) {
		s.sugar = reg
	}
}

// DevelopmentMode returns an option function that sets development mode on or off. "On" means the cache will
// always be bypassed and every template lookup will go to the loader.
func DevelopmentMode(mode bool) Option {
	return func(s *Set) {
		s.developmentMode = mode
		s.dumpEnabled = mode
	}
}

// dumpAvailable 报告当前 Set 是否允许模板调用 dump。
func (s *Set) dumpAvailable() bool { return s.dumpEnabled }

// GetTemplate tries to find (and parse, if not yet parsed) the template at the specified path.
//
// For example, GetTemplate("catalog/products.list") with extensions set to []string{"", ".html.jet",".jet"}
// will try to look for:
//  1. catalog/products.list
//  2. catalog/products.list.html.jet
//  3. catalog/products.list.jet
//
// in the set's templates cache, and if it can't find the template it will try to load the same paths via
// the loader, and, if parsed successfully, cache the template (unless running in development mode).
func (s *Set) GetTemplate(templatePath string) (t *Template, err error) {
	name := siblingPathOf(templatePath, "/")
	if s.developmentMode {
		return s.getTemplateFromLoader(name, true)
	}
	if tpl, ok := s.getTemplateFromCache(name); ok {
		return tpl, nil
	}
	// 只合并入口。递归加载 extends、import 时仍走 getSiblingTemplate，
	// 不让互相依赖的入口等待彼此的首次加载。
	load, _ := s.loading.LoadOrStore(name, sync.OnceValues(func() (*Template, error) {
		defer s.loading.Delete(name)
		if s.entryCache != nil {
			return s.loadTemplate(name, true, s.entryCache)
		}
		return s.getTemplate(name, true)
	}))
	return load.(func() (*Template, error))()
}

// InspectTemplate 完整编译入口以校验路由和块。共享依赖继续复用，
// 入口自身仅在实际访问时由 GetTemplate 加入缓存。
func (s *Set) InspectTemplate(templatePath string) (*Template, error) {
	name := siblingPathOf(templatePath, "/")
	if !s.developmentMode {
		if tpl, ok := s.getTemplateFromCache(name); ok {
			return tpl, nil
		}
	}
	return s.getTemplateFromLoader(name, true)
}

func (s *Set) getSiblingTemplate(templatePath, siblingPath string, cacheAfterParsing bool) (t *Template, err error) {
	return s.getTemplate(siblingPathOf(templatePath, siblingPath), cacheAfterParsing)
}

func siblingPathOf(templatePath, siblingPath string) string {
	templatePath = filepath.ToSlash(templatePath)
	siblingPath = filepath.ToSlash(siblingPath)
	if !path.IsAbs(templatePath) {
		siblingDir := path.Dir(siblingPath)
		templatePath = path.Join(siblingDir, templatePath)
	}
	return templatePath
}

// 递归加载只复用已编译的模板，不参与入口的并发等待。
func (s *Set) getTemplate(templatePath string, cacheAfterParsing bool) (t *Template, err error) {
	return s.loadTemplate(templatePath, cacheAfterParsing, s.cache)
}

func (s *Set) loadTemplate(templatePath string, cacheAfterParsing bool, target Cache) (t *Template, err error) {
	if !s.developmentMode {
		t, found := s.getTemplateFromCache(templatePath)
		if found {
			return t, nil
		}
	}

	t, err = s.getTemplateFromLoader(templatePath, cacheAfterParsing)
	if err == nil && cacheAfterParsing && !s.developmentMode {
		target.Put(templatePath, t)
	}
	return t, err
}

func (s *Set) getTemplateFromCache(templatePath string) (t *Template, ok bool) {
	// check path with all possible extensions in cache
	for _, extension := range s.extensions {
		canonicalPath := templatePath + extension
		if s.entryCache != nil {
			if t := s.entryCache.Get(canonicalPath); t != nil {
				return t, true
			}
		}
		if t := s.cache.Get(canonicalPath); t != nil {
			return t, true
		}
	}
	return nil, false
}

func (s *Set) getTemplateFromLoader(templatePath string, cacheAfterParsing bool) (t *Template, err error) {
	// check path with all possible extensions in loader
	for _, extension := range s.extensions {
		canonicalPath := templatePath + extension
		if found := s.loader.Exists(canonicalPath); found {
			return s.loadFromFile(canonicalPath, cacheAfterParsing)
		}
	}
	return nil, fmt.Errorf("template %s could not be found", templatePath)
}

func (s *Set) loadFromFile(templatePath string, cacheAfterParsing bool) (template *Template, err error) {
	f, err := s.loader.Open(templatePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return s.parse(templatePath, string(content), cacheAfterParsing)
}

// Parse parses `contents` as if it were located at `templatePath`, but won't put the result into the cache.
// Any referenced template (e.g. via `extends` or `import` statements) will be tried to be loaded from the cache.
// If a referenced template has to be loaded and parsed, it will also not be put into the cache after parsing.
func (s *Set) Parse(templatePath, contents string) (template *Template, err error) {
	template, _, err = s.ParseWithSource(templatePath, contents)
	return template, err
}

// ParseWithSource 与 Parse 共用编译流程。工具可继续检查展开后的属性，无需再次展开。
func (s *Set) ParseWithSource(templatePath, contents string) (*Template, string, error) {
	templatePath = filepath.ToSlash(templatePath)
	switch path.Base(templatePath) {
	case ".", "/":
		return nil, "", errors.New("template path has no base name")
	}
	// make sure it's absolute and clean it
	templatePath = path.Join("/", templatePath)

	return s.parseWithSource(templatePath, contents, false)
}

// globalsMap 无锁读取当前不可变全局符号表快照（供 resolve / LookupGlobal / dumpAll 使用）。
func (s *Set) globalsMap() VarMap {
	if snap := s.globalsSnap.Load(); snap != nil {
		return *snap
	}
	return nil
}

// AddGlobal adds a global variable into the Set,
// overriding any value previously set under the specified key.
// It returns the Set it was called on to allow for method chaining.
func (s *Set) AddGlobal(key string, i any) *Set {
	s.gmx.Lock()
	defer s.gmx.Unlock()
	cur := s.globalsMap()
	next := make(VarMap, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	next[key] = reflect.ValueOf(i)
	s.globalsSnap.Store(&next)
	return s
}

// LookupGlobal returns the global variable previously set under the specified key.
// It returns the nil interface and false if no variable exists under that key.
func (s *Set) LookupGlobal(key string) (val any, found bool) {
	val, found = s.globalsMap()[key]
	return
}

// AddGlobalFunc adds a global function into the Set,
// overriding any function previously set under the specified key.
// It returns the Set it was called on to allow for method chaining.
func (s *Set) AddGlobalFunc(key string, fn Func) *Set {
	return s.AddGlobal(key, fn)
}
