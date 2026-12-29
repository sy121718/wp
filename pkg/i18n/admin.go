package i18n

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/task"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	I18nListDefaultLimit = 100
	I18nListMaxLimit     = 500
)

var (
	ErrI18nUnavailable = errors.New("词条存储不可用")

	ErrI18nKeyEmpty = errors.New("词条 key 不能为空")

	ErrI18nLangEmpty = errors.New("语言不能为空")
	// ErrEntryNotFound 表示词库中没有该 (key, lang) 记录。
	ErrEntryNotFound = errors.New("词条不存在")

	ErrI18nValueEmpty = errors.New("词条内容不能为空")

	// ErrI18nSelectionEmpty 是「批量删除时一个词条都没选」。
	ErrI18nSelectionEmpty = errors.New("没有选中要删除的词条")

	// ErrI18nDefaultMissing 表示该 (key, lang) 没有内嵌种子出厂值，无法恢复默认。
	ErrI18nDefaultMissing = errors.New("该词条没有出厂默认值")
)

type Entry struct {
	ID         int64  `gorm:"column:id" json:"id"`
	Key        string `gorm:"column:item_key" json:"key"`
	Lang       string `gorm:"column:lang" json:"lang"`
	Value      string `gorm:"column:item_value" json:"value"`
	Category   string `gorm:"column:category" json:"category"`
	Remark     string `gorm:"column:remark" json:"remark"`
	Scope      string `gorm:"column:scope" json:"scope"`
	Status     int16  `gorm:"column:status" json:"status"`
	Customized bool   `gorm:"column:customized" json:"customized"`
	Seeded     bool   `gorm:"column:seeded" json:"seeded"`
	UpdateTime string `gorm:"column:update_time" json:"updateTime"`
	// HasDefault 表示内嵌种子里有该 (key, lang) 的出厂值，可以「恢复默认」。
	HasDefault bool `gorm:"-" json:"hasDefault"`
}

// fillDefaults 给列表行标注「有没有出厂默认值」，只读内嵌种子，不查库。
func fillDefaults(items []Entry) {
	seed, err := requireSeed()
	if err != nil {
		return
	}
	for i := range items {
		_, ok := seed.Lookup(items[i].Lang, items[i].Key)
		items[i].HasDefault = ok
	}
}

type EntryFilter struct {
	Keyword  string
	Lang     string
	Category string
	Scope    string
	Limit    int
	Offset   int
}

type EntryPageFilter struct {
	Keyword  string
	Lang     string
	Category string
	Scope    string
	Page     int
	Limit    int
}

type EntryPageResult struct {
	Items []Entry
	Total int64
	Page  int
	Limit int
}

func i18nAdminDB() (*gorm.DB, error) {
	db, err := database.GetDB()
	if err != nil || db == nil {
		return nil, ErrI18nUnavailable
	}
	return db, nil
}

func entriesQuery(db *gorm.DB, ctx context.Context, keyword, lang, category, scope string) *gorm.DB {
	q := db.WithContext(ctx).Table("sys_i18n")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + database.EscapeLikePattern(kw) + "%"
		q = q.Where("item_key LIKE ? OR item_value LIKE ?", like, like)
	}
	if lang := strings.TrimSpace(lang); lang != "" {
		q = q.Where("lang = ?", lang)
	}
	if cat := strings.TrimSpace(category); cat != "" {
		q = q.Where("category = ?", cat)
	}
	if sc := strings.TrimSpace(scope); sc != "" {
		q = q.Where("scope = ?", sc)
	}
	return q
}

func clampEntryLimit(limit int) int {
	if limit <= 0 {
		return I18nListDefaultLimit
	}
	if limit > I18nListMaxLimit {
		return I18nListMaxLimit
	}
	return limit
}

func ListEntries(ctx context.Context, f EntryFilter) (items []Entry, total int64, err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return nil, 0, err
	}
	q := entriesQuery(db, ctx, f.Keyword, f.Lang, f.Category, f.Scope)
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	limit := clampEntryLimit(f.Limit)
	if f.Offset < 0 {
		f.Offset = 0
	}
	if err = q.Order("item_key ASC, lang ASC").Limit(limit).Offset(f.Offset).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	fillDefaults(items)
	return items, total, nil
}

// PageFacts 是后台词条列表页一次装配所需的三份事实。
type PageFacts struct {
	Result     EntryPageResult
	Categories []string
	Scopes     []string
}

// ListPageFacts 一次取出「分页结果 + 分类维度 + 作用域维度」。
//
// 维度读失败按整页失败处理：忽略 err 会渲染成「词库里一个分类都没有」，
// 看着像数据没了。三份事实同源同请求，交给一个入口更不容易被拆散。
func ListPageFacts(ctx context.Context, f EntryPageFilter) (PageFacts, error) {
	res, err := ListEntriesPage(ctx, f)
	if err != nil {
		return PageFacts{}, err
	}
	categories, err := Categories(ctx)
	if err != nil {
		return PageFacts{}, err
	}
	scopes, err := Scopes(ctx)
	if err != nil {
		return PageFacts{}, err
	}
	return PageFacts{Result: res, Categories: categories, Scopes: scopes}, nil
}

func ListEntriesPage(ctx context.Context, f EntryPageFilter) (res EntryPageResult, err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return EntryPageResult{}, err
	}
	limit := clampEntryLimit(f.Limit)
	q := entriesQuery(db, ctx, f.Keyword, f.Lang, f.Category, f.Scope)
	var total int64
	if err = q.Count(&total).Error; err != nil {
		return EntryPageResult{}, err
	}
	page := pagination.ClampPage(f.Page, limit, total)
	if total == 0 {
		return EntryPageResult{
			Items: []Entry{},
			Total: 0,
			Page:  1,
			Limit: limit,
		}, nil
	}
	var items []Entry
	err = q.Order("item_key ASC, lang ASC").Limit(limit).Offset(pagination.PageOffset(page, limit)).Find(&items).Error
	if err != nil {
		return EntryPageResult{}, err
	}
	fillDefaults(items)
	return EntryPageResult{
		Items: items,
		Total: total,
		Page:  page,
		Limit: limit,
	}, nil
}

func CountByLang(ctx context.Context, lang string) (int64, error) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return 0, ErrI18nLangEmpty
	}
	counts, err := CountByLangs(ctx, []string{lang})
	if err != nil {
		return 0, err
	}
	return counts[lang], nil
}

// CountByLangs 批量统计一组语言在 sys_i18n 中的启用词条数（单次 GROUP BY 查询）。
func CountByLangs(ctx context.Context, langs []string) (map[string]int64, error) {
	clean := make([]string, 0, len(langs))
	seen := make(map[string]struct{}, len(langs))
	for _, l := range langs {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if _, ok := seen[l]; ok {
			continue
		}
		seen[l] = struct{}{}
		clean = append(clean, l)
	}
	out := make(map[string]int64, len(clean))
	if len(clean) == 0 {
		return out, nil
	}
	db, err := i18nAdminDB()
	if err != nil {
		return nil, err
	}
	type langCountRow struct {
		Lang  string `gorm:"column:lang"`
		Total int64  `gorm:"column:total"`
	}
	var rows []langCountRow
	if err = db.WithContext(ctx).Table("sys_i18n").
		Select("lang, COUNT(*) AS total").
		Where("lang IN ? AND status = 1", clean).
		Group("lang").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.Lang] = r.Total
	}
	return out, nil
}

func GetEntry(ctx context.Context, key, lang string) (entry *Entry, err error) {
	key, lang = strings.TrimSpace(key), strings.TrimSpace(lang)
	if key == "" {
		return nil, ErrI18nKeyEmpty
	}
	if lang == "" {
		return nil, ErrI18nLangEmpty
	}
	db, err := i18nAdminDB()
	if err != nil {
		return nil, err
	}
	var row Entry
	result := db.WithContext(ctx).Table("sys_i18n").Where("item_key = ? AND lang = ?", key, lang).Take(&row)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, ErrEntryNotFound
		}
		return nil, result.Error
	}
	rows := []Entry{row}
	fillDefaults(rows)
	row = rows[0]
	return &row, nil
}

func UpdateEntry(ctx context.Context, e Entry) (err error) {
	key, lang := strings.TrimSpace(e.Key), strings.TrimSpace(e.Lang)
	if key == "" {
		return ErrI18nKeyEmpty
	}
	if lang == "" {
		return ErrI18nLangEmpty
	}
	if strings.TrimSpace(e.Value) == "" {
		return ErrI18nValueEmpty
	}
	db, err := i18nAdminDB()
	if err != nil {
		return err
	}
	// 运营只改译文：分类、备注、scope、http_code 都由内嵌种子同步，改动会在下次同步时被覆盖。
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		result := tx.Table("sys_i18n").Where("item_key = ? AND lang = ?", key, lang).
			Updates(map[string]any{"item_value": e.Value, "customized": true, "update_time": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrEntryNotFound
		}
		_, berr := bumpRevision(tx)
		return berr
	})
	if err != nil {
		return err
	}
	reloadCacheAfterWrite()
	return nil
}

// Scopes 返回库中实际出现的作用域，按固定顺序（响应 → 枚举 → 后台 → 站点）。
func Scopes(ctx context.Context) (out []string, err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return nil, err
	}
	var rows []string
	if err = db.WithContext(ctx).Table("sys_i18n").
		Distinct().Pluck("scope", &rows).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		seen[r] = true
	}
	out = make([]string, 0, len(seen))
	for _, s := range []string{ScopeResponse, ScopeEnum, ScopeAdminUI, ScopeSiteUI} {
		if seen[s] {
			out = append(out, s)
			delete(seen, s)
		}
	}
	rest := make([]string, 0, len(seen))
	for s := range seen {
		rest = append(rest, s)
	}
	sort.Strings(rest)
	return append(out, rest...), nil
}

// HasDefault 报告该词条是否有内嵌种子出厂值（页面据此决定是否显示「恢复默认」）。
func HasDefault(key, langCode string) bool {
	seed, err := requireSeed()
	if err != nil {
		return false
	}
	_, ok := seed.Lookup(strings.TrimSpace(langCode), strings.TrimSpace(key))
	return ok
}

func Categories(ctx context.Context) (out []string, err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return nil, err
	}
	var rows []string
	if err = db.WithContext(ctx).Table("sys_i18n").
		Distinct().Where("category <> ''").Pluck("category", &rows).Error; err != nil {
		return nil, err
	}
	sort.Strings(rows)
	return rows, nil
}

func SaveEntry(ctx context.Context, e Entry) (err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return err
	}
	_, err = database.WithTx(ctx, db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, SaveEntriesTx(ctx, tx, e)
	})
	return err
}

// SaveEntriesTx 与业务记录同事务保存各语言内容，由 database.WithTx 在最外层提交后刷新缓存。
func SaveEntriesTx(ctx context.Context, tx *gorm.DB, entries ...Entry) error {
	if len(entries) == 0 {
		return nil
	}
	if tx == nil || tx.Statement == nil || !task.InTxScope(tx.Statement.Context) {
		return errors.New("词条写入必须位于 database.WithTx 提交作用域")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return errors.New("词条写入需要事务连接")
	}
	rows := make([]map[string]any, 0, len(entries))
	now := time.Now()
	for _, e := range entries {
		key := strings.TrimSpace(e.Key)
		lang := strings.TrimSpace(e.Lang)
		if key == "" {
			return ErrI18nKeyEmpty
		}
		if lang == "" {
			return ErrI18nLangEmpty
		}
		if strings.TrimSpace(e.Value) == "" {
			return ErrI18nValueEmpty
		}
		status := e.Status
		if status == 0 {
			status = 1
		}
		// 运营新建的词条不是种子行；同 key 已在种子里时由 customized 保护译文不被同步覆盖。
		rows = append(rows, map[string]any{
			"item_key":    key,
			"lang":        lang,
			"item_value":  e.Value,
			"category":    strings.TrimSpace(e.Category),
			"remark":      strings.TrimSpace(e.Remark),
			"status":      status,
			"http_code":   200,
			"scope":       scopeOrDefault(e.Scope),
			"customized":  true,
			"seeded":      false,
			"update_time": now,
		})
	}
	if err := lockSeedWrites(tx.WithContext(ctx)); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Table("sys_i18n").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "item_key"}, {Name: "lang"}},
		DoUpdates: clause.AssignmentColumns([]string{"item_value", "category", "remark", "status", "customized", "update_time"}),
	}).Create(rows).Error; err != nil {
		return err
	}
	if _, err := bumpRevision(tx); err != nil {
		return err
	}
	if !task.AfterCommit(tx.Statement.Context, reloadCacheAfterWrite) {
		return errors.New("词条写入的事务作用域已关闭")
	}
	return nil
}

// RestoreDefault 把词条译文恢复成内嵌种子出厂值，并清掉 customized 标记。
func RestoreDefault(ctx context.Context, key, langCode string) (value string, err error) {
	key, langCode = strings.TrimSpace(key), strings.TrimSpace(langCode)
	if key == "" {
		return "", ErrI18nKeyEmpty
	}
	if langCode == "" {
		return "", ErrI18nLangEmpty
	}
	seed, err := requireSeed()
	if err != nil {
		return "", err
	}
	want, ok := seed.Lookup(langCode, key)
	if !ok {
		return "", ErrI18nDefaultMissing
	}
	db, err := i18nAdminDB()
	if err != nil {
		return "", err
	}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		result := tx.Table("sys_i18n").Where("item_key = ? AND lang = ?", key, langCode).
			Updates(map[string]any{"item_value": want.Value, "customized": false, "seeded": true, "update_time": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrEntryNotFound
		}
		_, berr := bumpRevision(tx)
		return berr
	})
	if err != nil {
		return "", err
	}
	reloadCacheAfterWrite()
	return want.Value, nil
}

// scopeOrDefault 归一运营提交的 scope；空值与非法值落回 admin_ui。
func scopeOrDefault(scope string) string {
	scope = strings.TrimSpace(scope)
	if ValidScope(scope) {
		return scope
	}
	return ScopeAdminUI
}

func DeleteEntry(ctx context.Context, key, lang string) (err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return err
	}
	if strings.TrimSpace(key) == "" || strings.TrimSpace(lang) == "" {
		return ErrI18nKeyEmpty
	}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		res := tx.Table("sys_i18n").
			Where("item_key = ? AND lang = ?", strings.TrimSpace(key), strings.TrimSpace(lang)).
			Delete(nil)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			if _, berr := bumpRevision(tx); berr != nil {
				return berr
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	reloadCacheAfterWrite()
	return nil
}

// EntryRef 指向一条词条：(key, lang) 唯一确定 sys_i18n 里的一行。
type EntryRef struct {
	Key  string
	Lang string
}

// MissingEntry 是一条「要删但库里不存在」的词条。
//
// 它携带原始的 Key / Lang 而不是只留一句错误文本：handler 需要把它们放进
// data.items 让用户能定位是哪条没删成。
type MissingEntry struct {
	Key  string
	Lang string
}

// MissingEntriesError 表示批量删除里至少有一条不存在。
//
// 为什么不用 pkg/facing 的错误形状：pkg/i18n 是被 pkg/response 依赖的基础设施，
// 反过来 import pkg/facing 会把「错误声明 + 状态码」这条业务语义拖进词库层。
// 这里只交「哪几条不存在」这个事实，状态码与文案由 controller 转成自己的声明。
type MissingEntriesError struct {
	Items []MissingEntry
}

func (e *MissingEntriesError) Error() string {
	return "批量删除的 " + strconv.Itoa(len(e.Items)) + " 条词条不存在"
}

// DeleteEntries 批量删除词条：要么全删掉，要么一条都不删。
//
// 事务语义（逐条 DeleteEntry 做不到的）：
//   - 先做参数校验，任何一条 key/lang 为空即整批拒绝，不进事务；
//   - 事务内按 (key, lang) 升序 FOR UPDATE 锁住这批行 —— 与 DeleteEntry 单条路径
//     以及保存路径排同一个队，避免「校验时在、删的时候没了」的窗口；
//   - 锁回的行数必须等于请求条数，少一条就整批回滚并报 MissingEntriesError；
//   - 删除按**锁到的行 id** 精确下刀，不按 item_key：同一 key 的多语言是不同行，
//     按 key 删会连带删掉用户没勾的语言；
//   - 删除与锁在同一事务，行锁保证这中间没有别的连接插进来；
//   - 缓存重载只在提交之后做一次：事务回滚时缓存还是旧值，本来就不需要刷；
//   - 提交后的缓存重载失败只记日志并降级给自动刷新，不改写本次已提交的结果。
//
// 空选择在这里也直接拒绝：调用方不该把「什么都没选」当成「删了 0 条」的成功。
func DeleteEntries(ctx context.Context, refs []EntryRef) (deleted int, err error) {
	db, err := i18nAdminDB()
	if err != nil {
		return 0, err
	}
	if len(refs) == 0 {
		return 0, ErrI18nSelectionEmpty
	}

	normalized := make([]EntryRef, 0, len(refs))
	seen := make(map[EntryRef]struct{}, len(refs))
	for _, ref := range refs {
		key := strings.TrimSpace(ref.Key)
		lang := strings.TrimSpace(ref.Lang)
		if key == "" {
			return 0, ErrI18nKeyEmpty
		}
		if lang == "" {
			return 0, ErrI18nLangEmpty
		}
		item := EntryRef{Key: key, Lang: lang}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		normalized = append(normalized, item)
	}
	sort.Slice(normalized, func(i, j int) bool {
		if normalized[i].Key != normalized[j].Key {
			return normalized[i].Key < normalized[j].Key
		}
		return normalized[i].Lang < normalized[j].Lang
	})

	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		// 锁：按 (key, lang) 升序逐条 SELECT ... FOR UPDATE。
		// 一条查询锁不完「(key, lang) 组合」这批行，所以按排序后的顺序逐条锁 ——
		// 顺序固定，两个并发的批量删除才不会互相等成死锁。
		//
		// 锁到的 **行 id** 是后面删除的唯一依据。不能退回成「按 item_key IN (...) 删」：
		// 同一个 key 在三种语言下各有一行，用户只勾了两条，按 key 删会把没勾的
		// 那条一起删掉 —— 行数等式在有别的 key 命中时会露馅，但语义上已经错了。
		lockedIDs := make([]int64, 0, len(normalized))
		locked := make(map[EntryRef]struct{}, len(normalized))
		for _, item := range normalized {
			var ids []int64
			if lerr := tx.Table("sys_i18n").
				Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("item_key = ? AND lang = ?", item.Key, item.Lang).
				Pluck("id", &ids).Error; lerr != nil {
				return lerr
			}
			if len(ids) == 0 {
				continue
			}
			locked[item] = struct{}{}
			lockedIDs = append(lockedIDs, ids...)
		}

		if len(locked) != len(normalized) {
			missing := make([]MissingEntry, 0, len(normalized)-len(locked))
			for _, item := range normalized {
				if _, ok := locked[item]; ok {
					continue
				}
				missing = append(missing, MissingEntry{Key: item.Key, Lang: item.Lang})
			}
			// 返回错误让事务回滚：部分存在也不删，全成全败。
			return &MissingEntriesError{Items: missing}
		}

		res := tx.Table("sys_i18n").Where("id IN ?", lockedIDs).Delete(nil)
		if res.Error != nil {
			return res.Error
		}
		// 受影响行数必须与「锁住的那批行」逐条对上：多删或少删都是缺陷，整批回滚。
		if res.RowsAffected != int64(len(lockedIDs)) {
			return ErrI18nUnavailable
		}
		if _, berr := bumpRevision(tx); berr != nil {
			return berr
		}
		deleted = int(res.RowsAffected)
		return nil
	})
	if err != nil {
		return 0, err
	}

	// 缓存刷新放在提交之后：事务里刷新会把「还没提交的值」写进缓存。
	// 提交后的重载失败只降级给自动刷新，不把已提交的删除改写成失败结果。
	reloadCacheAfterWrite()
	return deleted, nil
}

// reloadCacheAfterWrite 在写事务提交后刷新词条缓存。
//
// 写入此刻已经提交：重载失败不能把一次已提交的写入伪装成失败，更不能宣称整批回滚。
// 按既有降级语义记日志，由 i18n 自动刷新（或下一次写入）收敛；这与词条后台既有的
// 「保存后立即重载、失败不当作保存失败」一致。
func reloadCacheAfterWrite() {
	if err := LoadCache(); err != nil {
		logger.Error(err, "词条已写入，但缓存重载失败；将在下次自动刷新时生效")
	}
}
