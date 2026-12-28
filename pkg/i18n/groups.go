package i18n

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// KeyCell 是某个词条 key 在一种语言下的对照单元。
// Missing 表示该语言还没有这一行（缺译），保存时走新建路径。
type KeyCell struct {
	Lang         string `json:"lang"`
	Value        string `json:"value"`
	Customized   bool   `json:"customized"`
	HasDefault   bool   `json:"hasDefault"`
	DefaultValue string `json:"defaultValue"`
	Missing      bool   `json:"missing"`
}

// KeyRow 是按 item_key 聚合的一行：同一词条的各语言译文并排对照。
type KeyRow struct {
	Key               string    `gorm:"column:item_key" json:"key"`
	Scope             string    `gorm:"column:scope" json:"scope"`
	Category          string    `gorm:"column:category" json:"category"`
	Remark            string    `gorm:"column:remark" json:"remark"`
	Customized        bool      `gorm:"column:customized" json:"customized"`
	UpdateTime        string    `gorm:"column:update_time" json:"updateTime"`
	FirstExistingLang string    `gorm:"-" json:"-"`
	Cells             []KeyCell `gorm:"-" json:"cells"`
}

// KeyFilter 是聚合对照视图的筛选条件：
//   - Customized 为真时只看运营改过译文的 key；
//   - MissingLang 非空时只看该语言缺译的 key。
type KeyFilter struct {
	Keyword      string
	Scope        string
	Scopes       []string
	Category     string
	Categories   []string
	Customized   bool
	MissingLang  string
	MissingLangs []string
	Page         int
	Limit        int
}

// KeyPageResult 是 key 级分页结果（Total 是 key 数，不是行数）。
type KeyPageResult struct {
	Pagination pagination.Page `json:"-"`
	Items      []KeyRow
	Total      int64
	Page       int
	Limit      int
}

// ListKeysPage 按 item_key 聚合分页，并把每种语言的译文/缺译/是否运营改过填进 Cells。
// langs 决定列顺序，缺行标 Missing 并给出出厂值预览。
func ListKeysPage(ctx context.Context, f KeyFilter, langs []string) (res KeyPageResult, err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return KeyPageResult{}, err
	}
	limit := clampEntryLimit(f.Limit)
	where, args := keyFilterSQL(f)
	var total int64
	countSQL := "SELECT COUNT(*) FROM (SELECT item_key FROM sys_i18n " + where + " GROUP BY item_key) t"
	if err = db.WithContext(ctx).Raw(countSQL, args...).Scan(&total).Error; err != nil {
		return KeyPageResult{}, err
	}
	paging := pagination.NewPage(total, f.Page, limit)
	page := paging.Page
	if total == 0 {
		return KeyPageResult{Pagination: pagination.NewPage(0, 1, limit), Items: []KeyRow{}, Total: 0, Page: 1, Limit: limit}, nil
	}
	listSQL := "SELECT item_key, MAX(scope) AS scope, MAX(category) AS category, MAX(remark) AS remark," +
		" bool_or(customized) AS customized, MAX(update_time) AS update_time" +
		" FROM sys_i18n " + where + " GROUP BY item_key ORDER BY item_key ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), limit, pagination.PageOffset(page, limit))
	var rows []KeyRow
	if err = db.WithContext(ctx).Raw(listSQL, listArgs...).Scan(&rows).Error; err != nil {
		return KeyPageResult{}, err
	}
	if err = fillKeyCells(ctx, db.WithContext(ctx), rows, langs); err != nil {
		return KeyPageResult{}, err
	}
	return KeyPageResult{Pagination: paging, Items: rows, Total: total, Page: page, Limit: limit}, nil
}

// KeyPageFacts 是聚合对照页一次装配所需的三份事实（同源同请求，读失败按整页失败）。
type KeyPageFacts struct {
	Result     KeyPageResult
	Categories []string
	Scopes     []string
}

// ActiveLangs 返回 sys_i18n 里实际出现过的语言代码，用于多语言对照页按需列展示。
func ActiveLangs(ctx context.Context) ([]string, error) {
	db, err := i18nAdminDB()
	if err != nil {
		return nil, err
	}
	var langs []string
	if err := db.WithContext(ctx).Table("sys_i18n").Distinct("lang").Order("lang ASC").Pluck("lang", &langs).Error; err != nil {
		return nil, err
	}
	return langs, nil
}

// ListKeyPageFacts 取出按 key 聚合的分页结果，并带上分类与作用域两个筛选维度。
func ListKeyPageFacts(ctx context.Context, f KeyFilter, langs []string) (KeyPageFacts, error) {
	res, err := ListKeysPage(ctx, f, langs)
	if err != nil {
		return KeyPageFacts{}, err
	}
	categories, err := Categories(ctx)
	if err != nil {
		return KeyPageFacts{}, err
	}
	scopes, err := Scopes(ctx)
	if err != nil {
		return KeyPageFacts{}, err
	}
	return KeyPageFacts{Result: res, Categories: categories, Scopes: scopes}, nil
}

// keyFilterSQL 组装 key 级筛选（作用在行上，随后按 item_key 分组）。
func keyFilterSQL(f KeyFilter) (string, []any) {
	conds := make([]string, 0, 5)
	args := make([]any, 0, 8)
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + database.EscapeLikePattern(kw) + "%"
		conds = append(conds, "(item_key LIKE ? OR item_value LIKE ?)")
		args = append(args, like, like)
	}
	if scopes := utils.MergeTrimmed(f.Scope, f.Scopes); len(scopes) == 1 {
		conds = append(conds, "scope = ?")
		args = append(args, scopes[0])
	} else if len(scopes) > 1 {
		conds = append(conds, "scope IN ("+sqlPlaceholders(len(scopes))+")")
		for _, s := range scopes {
			args = append(args, s)
		}
	}
	if cats := utils.MergeTrimmed(f.Category, f.Categories); len(cats) == 1 {
		conds = append(conds, "category = ?")
		args = append(args, cats[0])
	} else if len(cats) > 1 {
		conds = append(conds, "category IN ("+sqlPlaceholders(len(cats))+")")
		for _, c := range cats {
			args = append(args, c)
		}
	}
	if f.Customized {
		conds = append(conds, "customized = true")
	}
	if missingLangs := utils.MergeTrimmed(f.MissingLang, f.MissingLangs); len(missingLangs) == 1 {
		conds = append(conds, "NOT EXISTS (SELECT 1 FROM sys_i18n m WHERE m.item_key = sys_i18n.item_key AND m.lang = ?)")
		args = append(args, missingLangs[0])
	} else if len(missingLangs) > 1 {
		parts := make([]string, 0, len(missingLangs))
		for _, ml := range missingLangs {
			parts = append(parts, "NOT EXISTS (SELECT 1 FROM sys_i18n m WHERE m.item_key = sys_i18n.item_key AND m.lang = ?)")
			args = append(args, ml)
		}
		conds = append(conds, "("+strings.Join(parts, " OR ")+")")
	}
	if len(conds) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

func sqlPlaceholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// fillKeyCells 取本页 key 的全部语言行，按 langs 顺序组装对照单元。
func fillKeyCells(ctx context.Context, db *gorm.DB, rows []KeyRow, langs []string) error {
	if len(rows) == 0 {
		return nil
	}
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, r.Key)
	}
	var entries []Entry
	if err := db.WithContext(ctx).Table("sys_i18n").Where("item_key IN ?", keys).Find(&entries).Error; err != nil {
		return err
	}
	byKey := make(map[string]map[string]Entry, len(rows))
	for _, e := range entries {
		if byKey[e.Key] == nil {
			byKey[e.Key] = make(map[string]Entry)
		}
		byKey[e.Key][e.Lang] = e
	}
	seed, _ := requireSeed()
	for i := range rows {
		rows[i].FirstExistingLang = ""
		cells := make([]KeyCell, 0, len(langs))
		for _, langCode := range langs {
			cell := KeyCell{Lang: langCode, Missing: true}
			if seed != nil {
				if def, ok := seed.Lookup(langCode, rows[i].Key); ok {
					cell.HasDefault = true
					cell.DefaultValue = def.Value
				}
			}
			if e, ok := byKey[rows[i].Key][langCode]; ok {
				if rows[i].FirstExistingLang == "" {
					rows[i].FirstExistingLang = langCode
				}
				cell.Missing = false
				cell.Value = e.Value
				cell.Customized = e.Customized
			}
			cells = append(cells, cell)
		}
		rows[i].Cells = cells
	}
	return nil
}
