package navigationdto

import (
	l10ncontract "go_wp/internal/module/l10n/contract"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
)

// NavigationMenuRow 是导航菜单结构表的一行事实；档位与文案由模板取词。
type NavigationMenuRow struct {
	ID    string
	Title string
	Path  string

	Depth int

	Target     string
	SourceType string
	First      bool
	Last       bool

	PanelBlockID string
	PanelWidth   string

	UpdatedAt string
}

// NavigationSourceGroup 是「从已有内容添加」的一个来源分组。
type NavigationSourceGroup struct {
	Type string

	Title string

	Items []NavigationSourceItem

	Usable bool
}

// NavigationSourceItem 是来源候选的一项事实。
type NavigationSourceItem struct {
	ID    string
	Label string
	Title string
	URL   string
}

// NavigationPanelBlockOption 是导航编辑抽屉里面板块下拉的一项。
type NavigationPanelBlockOption struct {
	ID   string
	Name string
}

// NavigationsPageResp 是导航菜单整页的渲染数据。
type NavigationsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sites           []projectcontract.SiteResp
	SelectedSiteID  string
	Kind            string
	Rows            []NavigationMenuRow

	ParentOptions []NavigationMenuRow

	SourceGroups []NavigationSourceGroup

	MenuID string

	LoadError string
}

// NavigationsNewPageResp 是新建菜单项整页的渲染数据。
type NavigationsNewPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sites           []projectcontract.SiteResp
	SelectedSiteID  string
	Kind            string

	ParentOptions []NavigationMenuRow
	SourceGroups  []NavigationSourceGroup
}

// NavigationEditPageResp 是编辑菜单项整页的渲染数据。
type NavigationEditPageResp struct {
	Projects       []projectcontract.ProjectResp
	Sites          []projectcontract.SiteResp
	SelectedSiteID string

	Echo NavigationEditEcho

	PanelAvail  bool
	PanelBlocks []NavigationPanelBlockOption

	// L10n 是编辑页的语种与槽位事实：非主语言时模板锁定非本地化字段，只渲染可翻译槽位。
	L10n l10ncontract.EditFacts
}

// NavigationEditEcho 是导航编辑抽屉的回显事实。
type NavigationEditEcho struct {
	ID, ProjectID, SiteID, Kind, Title, Path, Target, UpdatedAt string
	PanelBlockID, PanelWidth                                    string
}

// NavigationEditFormResp 是导航编辑抽屉片段的数据。
type NavigationEditFormResp struct {
	CSRFToken          string
	NavEditEcho        any
	NavEditError       string
	NavEditPanelAvail  bool
	NavEditPanelBlocks any
}

// TranslationLangOption 是导航译文工作台的语言切换项。
type TranslationLangOption struct {
	Code   string
	Label  string
	Active bool
}

// NavigationTranslationRow 是导航译文工作台的一行内容事实。
type NavigationTranslationRow struct {
	Context    string
	NodeID     string
	Kind       string
	Path       string
	Source     string
	SourceHash string
	Target     string
	Translated bool
}

// NavigationTranslationGroup 是按导航位置分组的译文行。
type NavigationTranslationGroup struct {
	Kind  string
	Title string
	Rows  []NavigationTranslationRow

	LoadFailed bool

	LoadError NavigationLoadError
}

// NavigationLoadError 是译文分组读取失败的错误事实（key + 兜底），由模板取词。
type NavigationLoadError struct {
	Key      string
	Fallback string
}

// NavigationTranslationsPageResp 是导航译文工作台整页的渲染数据。
type NavigationTranslationsPageResp struct {
	Title        string
	ProjectID    string
	Keyword      string
	NoProject    bool
	HasData      bool
	VisibleCount int
	Lang         string
	Langs        []TranslationLangOption
	Groups       []NavigationTranslationGroup

	LoadDegraded bool
	RowCount     int
	Done         int
	Saved        bool
	SavedNote    string
	Errors       []string

	SuccessURL string

	kindsByHash map[string][]string
}

// Filter 按关键词过滤可见行：只收窄展示行，不改变行的事实。
func (d *NavigationTranslationsPageResp) Filter(keyword string) {
	d.Keyword = keyword
	d.VisibleCount = d.RowCount
	if keyword == "" {
		return
	}
	needle := strings.ToLower(keyword)
	for i := range d.Groups {
		rows := d.Groups[i].Rows
		selected := make([]NavigationTranslationRow, 0, len(rows))
		for _, row := range rows {
			if strings.Contains(strings.ToLower(row.Source+" "+row.Path), needle) {
				selected = append(selected, row)
			}
		}
		d.Groups[i].Rows = selected
		d.VisibleCount -= len(rows) - len(selected)
	}
}

// AnyGroupFailed 回答「是否有分组读取失败」。
func (d *NavigationTranslationsPageResp) AnyGroupFailed() bool {
	if d == nil {
		return false
	}
	for i := range d.Groups {
		if d.Groups[i].LoadFailed {
			return true
		}
	}
	return false
}

// NoteHashKind 记录同一译文哈希在哪些导航位置出现。
func (d *NavigationTranslationsPageResp) NoteHashKind(hash, kind string) {
	if d == nil || hash == "" || kind == "" {
		return
	}
	if d.kindsByHash == nil {
		d.kindsByHash = map[string][]string{}
	}
	for _, k := range d.kindsByHash[hash] {
		if k == kind {
			return
		}
	}
	d.kindsByHash[hash] = append(d.kindsByHash[hash], kind)
}

// KindsForHashes 交出一批哈希涉及的导航位置；没有命中时回落到 fallback。
func (d *NavigationTranslationsPageResp) KindsForHashes(hashes map[string]bool, fallback []string) []string {
	if d == nil || len(hashes) == 0 {
		return nil
	}
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	for h := range hashes {
		for _, kind := range d.kindsByHash[h] {
			if strings.TrimSpace(kind) == "" || seen[kind] {
				continue
			}
			seen[kind] = true
			out = append(out, kind)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

// SourceOf 按哈希找回一条译文行事实。
func (d *NavigationTranslationsPageResp) SourceOf(hash string) (NavigationTranslationRow, bool) {
	for _, g := range d.Groups {
		for _, r := range g.Rows {
			if r.SourceHash == hash {
				return r, true
			}
		}
	}
	return NavigationTranslationRow{}, false
}
