package i18n

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/logger"
)

// 词条默认源是 public/lang 的内嵌 JSON，DB 只是它的运营副本。
// 同步、首次分类与运营写入共用同一把顾问锁，避免两个实例同时改水位或互相覆盖。

const seedLockSQL = "SELECT pg_advisory_xact_lock(hashtextextended('sys_i18n:sync', 0))"

var (
	// ErrSeedNotClassified 表示库中已有词条但没有首次分类水位：必须先对照旧默认词库分类。
	ErrSeedNotClassified = errors.New("词条首次分类尚未完成")

	// ErrSeedDigestMismatch 表示实例接受过的种子摘要与当前内嵌种子不一致。
	ErrSeedDigestMismatch = errors.New("内嵌词条种子摘要与实例已接受的摘要不一致")
)

func lockSeedWrites(tx *gorm.DB) error {
	if err := tx.Exec(seedLockSQL).Error; err != nil {
		return fmt.Errorf("获取词条同步顾问锁失败: %w", err)
	}
	return nil
}

// 空库中已有资源版本行，摘要为 NULL 才表示尚未初始化。
type seedState struct {
	Revision     int64      `gorm:"column:revision"`
	ManifestSHA  *string    `gorm:"column:manifest_sha256"`
	ClassifiedAt *time.Time `gorm:"column:classified_at"`
}

func (s seedState) digest() string {
	if s.ManifestSHA == nil {
		return ""
	}
	return *s.ManifestSHA
}

// SyncResult 是一次同步的实际改动量。
type SyncResult struct {
	Inserted int
	Updated  int
	Detached int
	Deleted  int
	Revision int64
}

// Changed 报告本次同步是否改动了词条（决定要不要重载缓存与失效站点）。
func (r SyncResult) Changed() bool {
	return r.Inserted+r.Updated+r.Detached+r.Deleted > 0
}

type seedRef struct {
	Lang string
	Key  string
}

type dbSeedRow struct {
	Key        string  `gorm:"column:item_key"`
	Lang       string  `gorm:"column:lang"`
	Value      string  `gorm:"column:item_value"`
	HTTPCode   int     `gorm:"column:http_code"`
	Category   *string `gorm:"column:category"`
	Remark     *string `gorm:"column:remark"`
	Scope      string  `gorm:"column:scope"`
	Customized bool    `gorm:"column:customized"`
	Seeded     bool    `gorm:"column:seeded"`
}

func (r dbSeedRow) category() string {
	if r.Category == nil {
		return ""
	}
	return *r.Category
}

func (r dbSeedRow) remark() string {
	if r.Remark == nil {
		return ""
	}
	return *r.Remark
}

// seedWriteRow 是写库用的行（含全部由种子管理的列）。
type seedWriteRow struct {
	Key        string    `gorm:"column:item_key"`
	Lang       string    `gorm:"column:lang"`
	Value      string    `gorm:"column:item_value"`
	HTTPCode   int       `gorm:"column:http_code"`
	Category   string    `gorm:"column:category"`
	Remark     string    `gorm:"column:remark"`
	Status     int16     `gorm:"column:status"`
	Scope      string    `gorm:"column:scope"`
	Customized bool      `gorm:"column:customized"`
	Seeded     bool      `gorm:"column:seeded"`
	CreateTime time.Time `gorm:"column:create_time"`
	UpdateTime time.Time `gorm:"column:update_time"`
}

// SyncDefaults 把内嵌种子同步进 sys_i18n：新增词条插入，代码元数据始终跟随种子，
// 运营改过的译文（customized=true）保持不动，退出种子且未被改过的行清理，
// 退出种子但被改过的行降级为运营词条（seeded=false）继续保留。
func SyncDefaults(ctx context.Context, db *gorm.DB) (res SyncResult, err error) {
	if db == nil {
		return res, ErrI18nUnavailable
	}
	seed, err := requireSeed()
	if err != nil {
		return res, fmt.Errorf("加载内嵌词条种子失败: %w", err)
	}
	digest := seed.DigestOf()

	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		state, err := readSeedState(tx)
		if err != nil {
			return err
		}
		if state.ManifestSHA != nil && state.digest() != digest {
			return fmt.Errorf("%w：实例已接受 %s，当前内嵌种子 %s，确认切换后执行 cmd/lang-seed --accept --write", ErrSeedDigestMismatch, shortDigest(state.digest()), shortDigest(digest))
		}
		if state.ClassifiedAt == nil {
			if err := requireEmptySeedTable(tx); err != nil {
				return err
			}
			if err := writeSeedState(tx, digest, time.Now()); err != nil {
				return err
			}
		} else if state.ManifestSHA == nil {
			return fmt.Errorf("%w：首次分类已完成，需执行 cmd/lang-seed --accept --write", ErrSeedDigestMismatch)
		}
		// 即使没有词条变化，也向部署命令报告当前版本。
		res.Revision = state.Revision
		return applySeed(tx, seed, &res)
	})
	if err != nil {
		return res, err
	}
	if res.Changed() {
		logger.WithFields(map[string]any{
			"inserted": res.Inserted,
			"updated":  res.Updated,
			"detached": res.Detached,
			"deleted":  res.Deleted,
			"revision": res.Revision,
		}).Info("词条种子同步完成")
	}
	return res, nil
}

func applySeed(tx *gorm.DB, seed *Seed, res *SyncResult) error {
	var rows []dbSeedRow
	if err := tx.Table("sys_i18n").
		Select("item_key", "lang", "item_value", "http_code", "category", "remark", "scope", "customized", "seeded").
		Find(&rows).Error; err != nil {
		return fmt.Errorf("读取现有词条失败: %w", err)
	}
	existing := make(map[seedRef]dbSeedRow, len(rows))
	for _, r := range rows {
		existing[seedRef{Lang: r.Lang, Key: r.Key}] = r
	}

	want := make(map[seedRef]SeedEntry, len(rows))
	for _, langCode := range seed.Langs() {
		for _, e := range seed.Entries(langCode) {
			want[seedRef{Lang: langCode, Key: e.Key}] = e
		}
	}

	now := time.Now().UTC()
	var upserts, metaOnly []seedWriteRow
	var deletes, detaches []seedRef

	refs := make([]seedRef, 0, len(want))
	for ref := range want {
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Lang != refs[j].Lang {
			return refs[i].Lang < refs[j].Lang
		}
		return refs[i].Key < refs[j].Key
	})

	for _, ref := range refs {
		e := want[ref]
		row, ok := existing[ref]
		if !ok {
			upserts = append(upserts, seedRowOf(ref, e, now, 1))
			res.Inserted++
			continue
		}
		metaChanged := row.Scope != e.Scope || row.HTTPCode != e.HTTPCode ||
			row.category() != e.Category || row.remark() != e.Remark || !row.Seeded
		valueChanged := row.Value != e.Value
		if row.Customized {
			if metaChanged {
				metaOnly = append(metaOnly, seedRowOf(ref, e, now, 0))
				res.Updated++
			}
			continue
		}
		if metaChanged || valueChanged {
			upserts = append(upserts, seedRowOf(ref, e, now, 1))
			res.Updated++
		}
	}

	for ref, row := range existing {
		if _, ok := want[ref]; ok {
			continue
		}
		if !row.Seeded {
			continue
		}
		if row.Customized {
			detaches = append(detaches, ref)
			continue
		}
		deletes = append(deletes, ref)
	}
	sortRefs(deletes)
	sortRefs(detaches)

	if err := upsertSeedRows(tx, upserts, true); err != nil {
		return err
	}
	if err := upsertSeedRows(tx, metaOnly, false); err != nil {
		return err
	}
	if err := detachSeedRows(tx, detaches); err != nil {
		return err
	}
	if err := deleteSeedRows(tx, deletes); err != nil {
		return err
	}
	res.Detached = len(detaches)
	res.Deleted = len(deletes)

	if !res.Changed() {
		return nil
	}
	rev, err := bumpRevision(tx)
	if err != nil {
		return err
	}
	res.Revision = rev
	return nil
}

func seedRowOf(ref seedRef, e SeedEntry, now time.Time, status int16) seedWriteRow {
	return seedWriteRow{
		Key:        ref.Key,
		Lang:       ref.Lang,
		Value:      e.Value,
		HTTPCode:   e.HTTPCode,
		Category:   e.Category,
		Remark:     e.Remark,
		Status:     status,
		Scope:      e.Scope,
		Customized: false,
		Seeded:     true,
		CreateTime: now,
		UpdateTime: now,
	}
}

// upsertSeedRows 写种子行。withValue=false 时只更新代码元数据，运营译文保持不动。
func upsertSeedRows(tx *gorm.DB, rows []seedWriteRow, withValue bool) error {
	if len(rows) == 0 {
		return nil
	}
	assignments := map[string]any{
		"scope":       gorm.Expr("excluded.scope"),
		"http_code":   gorm.Expr("excluded.http_code"),
		"category":    gorm.Expr("excluded.category"),
		"remark":      gorm.Expr("excluded.remark"),
		"seeded":      gorm.Expr("true"),
		"update_time": gorm.Expr("excluded.update_time"),
	}
	if withValue {
		assignments["item_value"] = gorm.Expr("excluded.item_value")
	}
	return tx.Table("sys_i18n").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "item_key"}, {Name: "lang"}},
		DoUpdates: clause.Assignments(assignments),
	}).CreateInBatches(rows, 500).Error
}

func detachSeedRows(tx *gorm.DB, refs []seedRef) error {
	for _, ref := range refs {
		if err := tx.Table("sys_i18n").
			Where("item_key = ? AND lang = ?", ref.Key, ref.Lang).
			Updates(map[string]any{"seeded": false, "update_time": time.Now().UTC()}).Error; err != nil {
			return fmt.Errorf("降级运营词条 %s/%s 失败: %w", ref.Key, ref.Lang, err)
		}
	}
	return nil
}

func deleteSeedRows(tx *gorm.DB, refs []seedRef) error {
	for _, ref := range refs {
		if err := tx.Table("sys_i18n").
			Where("item_key = ? AND lang = ? AND seeded = ? AND customized = ?", ref.Key, ref.Lang, true, false).
			Delete(nil).Error; err != nil {
			return fmt.Errorf("清理退出种子的词条 %s/%s 失败: %w", ref.Key, ref.Lang, err)
		}
	}
	return nil
}

func sortRefs(refs []seedRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Lang != refs[j].Lang {
			return refs[i].Lang < refs[j].Lang
		}
		return refs[i].Key < refs[j].Key
	})
}

func readSeedState(tx *gorm.DB) (seedState, error) {
	var state seedState
	if err := tx.Table("sys_i18n_revision").
		Select("revision", "manifest_sha256", "classified_at").
		Where("id = 1").Find(&state).Error; err != nil {
		return state, fmt.Errorf("读取词条种子水位失败: %w", err)
	}
	return state, nil
}

// 未分类的库只有在没有任何词条时才能直接初始化，显式接受摘要也不能跳过首次分类。
func requireEmptySeedTable(tx *gorm.DB) error {
	var count int64
	if err := tx.Table("sys_i18n").Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w：库中已有 %d 行词条却没有分类水位，先执行 cmd/lang-seed --classify --baseline <旧默认词库导出> --write", ErrSeedNotClassified, count)
	}
	return nil
}

// 种子水位和资源版本独立更新。首次分类时间由第一次成功写入决定。
func writeSeedState(tx *gorm.DB, digest string, now time.Time) error {
	row := map[string]any{
		"id":               1,
		"manifest_sha256":  digest,
		"classified_at":    now.UTC(),
		"seed_update_time": now.UTC(),
	}
	return tx.Table("sys_i18n_revision").Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"manifest_sha256":  gorm.Expr("excluded.manifest_sha256"),
			"classified_at":    gorm.Expr("coalesce(sys_i18n_revision.classified_at, excluded.classified_at)"),
			"seed_update_time": gorm.Expr("excluded.seed_update_time"),
		}),
	}).Create(row).Error
}

// AcceptSeed 把实例接受的水位切到当前内嵌种子摘要，并返回切换前后的差异摘要行。
func AcceptSeed(ctx context.Context, db *gorm.DB) (string, error) {
	if db == nil {
		return "", ErrI18nUnavailable
	}
	seed, err := requireSeed()
	if err != nil {
		return "", fmt.Errorf("加载内嵌词条种子失败: %w", err)
	}
	digest := seed.DigestOf()
	prev := ""
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		state, err := readSeedState(tx)
		if err != nil {
			return err
		}
		if state.ClassifiedAt == nil {
			if err := requireEmptySeedTable(tx); err != nil {
				return err
			}
		}
		prev = state.digest()
		return writeSeedState(tx, digest, time.Now())
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("词条种子水位：%s -> %s", shortDigest(prev), shortDigest(digest)), nil
}

// SeedDiff 描述库中词条与内嵌种子的一处差异。
type SeedDiff struct {
	Lang   string
	Key    string
	Kind   string
	Detail string
}

// VerifySeed 只读对比库与内嵌种子，返回全部差异（不写任何东西）。
func VerifySeed(ctx context.Context, db *gorm.DB) ([]SeedDiff, error) {
	if db == nil {
		return nil, ErrI18nUnavailable
	}
	seed, err := requireSeed()
	if err != nil {
		return nil, fmt.Errorf("加载内嵌词条种子失败: %w", err)
	}
	var rows []dbSeedRow
	if err := db.WithContext(ctx).Table("sys_i18n").
		Select("item_key", "lang", "item_value", "http_code", "category", "remark", "scope", "customized", "seeded").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	existing := make(map[seedRef]dbSeedRow, len(rows))
	for _, r := range rows {
		existing[seedRef{Lang: r.Lang, Key: r.Key}] = r
	}
	var out []SeedDiff
	for _, langCode := range seed.Langs() {
		for _, e := range seed.Entries(langCode) {
			ref := seedRef{Lang: langCode, Key: e.Key}
			row, ok := existing[ref]
			if !ok {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "missing", Detail: "库中缺少该词条"})
				continue
			}
			delete(existing, ref)
			if row.Scope != e.Scope {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "scope", Detail: fmt.Sprintf("%s -> %s", row.Scope, e.Scope)})
			}
			if row.HTTPCode != e.HTTPCode {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "http_code", Detail: fmt.Sprintf("%d -> %d", row.HTTPCode, e.HTTPCode)})
			}
			if row.category() != e.Category {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "category", Detail: fmt.Sprintf("%q -> %q", row.category(), e.Category)})
			}
			if row.remark() != e.Remark {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "remark", Detail: "备注与种子不一致"})
			}
			if !row.Seeded {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "seeded", Detail: "未标记为种子行"})
			}
			if !row.Customized && row.Value != e.Value {
				out = append(out, SeedDiff{Lang: langCode, Key: e.Key, Kind: "value", Detail: "未标记为自定义却与出厂值不同"})
			}
		}
	}
	for ref, row := range existing {
		if row.Seeded {
			out = append(out, SeedDiff{Lang: ref.Lang, Key: ref.Key, Kind: "stale", Detail: "种子已退出但行仍在"})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Lang != out[j].Lang {
			return out[i].Lang < out[j].Lang
		}
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].Kind < out[j].Kind
	})
	return out, nil
}

// BackfillScope 按种子规则重算库中每行的 scope（老库升级用，不做分类与删除）。
func BackfillScope(ctx context.Context, db *gorm.DB) (int, error) {
	if db == nil {
		return 0, ErrI18nUnavailable
	}
	var rows []dbSeedRow
	if err := db.WithContext(ctx).Table("sys_i18n").
		Select("item_key", "lang", "item_value", "http_code", "category", "remark", "scope", "customized", "seeded").
		Find(&rows).Error; err != nil {
		return 0, err
	}
	changed := 0
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, r := range rows {
			scope := ClassifyScope(r.Key, r.category(), r.remark())
			if scope == r.Scope {
				continue
			}
			if err := tx.Table("sys_i18n").Where("item_key = ? AND lang = ?", r.Key, r.Lang).
				Update("scope", scope).Error; err != nil {
				return err
			}
			changed++
		}
		return nil
	})
	return changed, err
}

func bumpRevision(tx *gorm.DB) (int64, error) {
	row := map[string]any{"id": 1, "revision": 1, "update_time": time.Now().UTC()}
	if err := tx.Table("sys_i18n_revision").Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"revision":    gorm.Expr("sys_i18n_revision.revision + 1"),
			"update_time": gorm.Expr("excluded.update_time"),
		}),
	}).Create(row).Error; err != nil {
		return 0, fmt.Errorf("更新词条版本号失败: %w", err)
	}
	var rev struct {
		Revision int64 `gorm:"column:revision"`
	}
	if err := tx.Table("sys_i18n_revision").Select("revision").Where("id = 1").Scan(&rev).Error; err != nil {
		return 0, err
	}
	return rev.Revision, nil
}

func shortDigest(digest string) string {
	digest = strings.TrimSpace(digest)
	if digest == "" {
		return "(空)"
	}
	if len(digest) <= 12 {
		return digest
	}
	return digest[:12]
}

// ClassifyResult 是首次分类的实际结果。
type ClassifyResult struct {
	AlreadyDone bool
	Scanned     int
	Customized  int
	Seeded      int
}

// ClassifySeed 把库中现有词条与改动前的出厂词库逐条对照：译文与旧出厂值相同的行不算运营改动
// （customized=false），其余（差异行、无旧基线、运营自建 key、额外语言）都按运营改动保护。
// 分类完成后写下水位的 classified_at，重复执行不再重新分类。
//
// baseline 是 lang -> key -> 改动前的出厂译文；空 baseline 表示没有可比对的旧词库，
// 此时除「种子里存在且译文等于当前出厂值」外一律按运营改动保护。
func ClassifySeed(ctx context.Context, db *gorm.DB, baseline map[string]map[string]string) (ClassifyResult, error) {
	var res ClassifyResult
	if db == nil {
		return res, ErrI18nUnavailable
	}
	seed, err := requireSeed()
	if err != nil {
		return res, fmt.Errorf("加载内嵌词条种子失败: %w", err)
	}
	seedSet := make(map[seedRef]struct{})
	factory := make(map[seedRef]string)
	for _, code := range seed.Langs() {
		for _, e := range seed.Entries(code) {
			ref := seedRef{Lang: code, Key: e.Key}
			seedSet[ref] = struct{}{}
			factory[ref] = e.Value
		}
	}

	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSeedWrites(tx); err != nil {
			return err
		}
		state, err := readSeedState(tx)
		if err != nil {
			return err
		}
		if state.ClassifiedAt != nil {
			res.AlreadyDone = true
			return nil
		}
		var rows []struct {
			ID    int64  `gorm:"column:id"`
			Key   string `gorm:"column:item_key"`
			Lang  string `gorm:"column:lang"`
			Value string `gorm:"column:item_value"`
		}
		if err := tx.Table("sys_i18n").Select("id", "item_key", "lang", "item_value").Find(&rows).Error; err != nil {
			return err
		}
		res.Scanned = len(rows)
		now := time.Now().UTC()
		for _, row := range rows {
			ref := seedRef{Lang: row.Lang, Key: row.Key}
			_, inSeed := seedSet[ref]
			customized := true
			if base, ok := baseline[row.Lang][row.Key]; ok && base == row.Value {
				customized = false
			} else if inSeed && factory[ref] == row.Value {
				customized = false
			}
			if customized {
				res.Customized++
			}
			if inSeed {
				res.Seeded++
			}
			if err := tx.Table("sys_i18n").Where("id = ?", row.ID).
				Updates(map[string]any{"customized": customized, "seeded": inSeed, "update_time": now}).Error; err != nil {
				return fmt.Errorf("分类词条 %s/%s 失败: %w", row.Key, row.Lang, err)
			}
		}
		// 旧库若已有接受过的摘要，分类不能代替显式切换。
		digest := seed.DigestOf()
		if state.ManifestSHA != nil {
			digest = state.digest()
		}
		return writeSeedState(tx, digest, now)
	})
	return res, err
}
