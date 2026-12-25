package l10n

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/pkg/database"
)

// 存储层错误：调用方按错误类型转 409 / 404，不把内部原文交给前端。
var (
	ErrNotFound   = errors.New("l10n slot not found")
	ErrConflict   = errors.New("l10n slot conflict")
	ErrInvalidKey = errors.New("l10n invalid slot key")
)

// TableName 对齐 public/schema/tables/sys_localization.sql。
const TableNameSysLocalization = "sys_localization"

// Row 是 sys_localization 的一行；两侧字段整侧同为空或同为非空由 DDL 约束保证。
type Row struct {
	ProjectID          string
	EntityType         string
	EntityID           string
	SlotPath           string
	Lang               string
	FieldKind          string
	ApprovedText       *string
	ApprovedSourceHash *string
	ApprovedSourceText *string
	ApprovedEngine     *string
	ApprovedAt         *time.Time
	DraftText          *string
	DraftSourceHash    *string
	DraftEngine        *string
	DraftJobID         *string
	DraftUpdatedAt     *time.Time
	RowToken           string
	Version            int64
	UpdateTime         time.Time
}

// TableName 绑定真实表名。
func (Row) TableName() string { return TableNameSysLocalization }

// Effective 返回构建期可用的已审值；stale 表示已审源哈希与当前原文哈希不同。
func (r Row) Effective(currentSourceHash string) (text string, stale bool, ok bool) {
	if r.ApprovedText == nil {
		return "", false, false
	}
	stale = r.ApprovedSourceHash == nil || *r.ApprovedSourceHash != currentSourceHash
	return *r.ApprovedText, stale, true
}

// Draft 返回待审草稿值及其是否针对当前原文。
func (r Row) Draft(currentSourceHash string) (text string, stale bool, ok bool) {
	if r.DraftText == nil {
		return "", false, false
	}
	stale = r.DraftSourceHash == nil || *r.DraftSourceHash != currentSourceHash
	return *r.DraftText, stale, true
}

// Slot 唯一标识一个本地化槽位。
type Slot struct {
	EntityType string
	EntityID   string
	SlotPath   string
	Lang       string
	FieldKind  FieldKind
}

func (s Slot) validate() error {
	if strings.TrimSpace(s.EntityType) == "" || strings.TrimSpace(s.EntityID) == "" ||
		strings.TrimSpace(s.SlotPath) == "" || strings.TrimSpace(s.Lang) == "" {
		return fmt.Errorf("%w: entity type, entity id, slot path and lang are required", ErrInvalidKey)
	}
	if !s.FieldKind.Valid() {
		return fmt.Errorf("%w: unknown field kind %q", ErrInvalidKey, s.FieldKind)
	}
	return nil
}

// where 返回槽位条件（不含工程过滤，工程由调用方拼接并走 RLS）。
func (s Slot) where() []any {
	return []any{"entity_type = ? AND entity_id = ? AND slot_path = ? AND lang = ?",
		s.EntityType, s.EntityID, s.SlotPath, s.Lang}
}

// Approved 是一次已审写入的完整内容。
type Approved struct {
	Text       string
	SourceText string
	Engine     string
	At         time.Time
}

// Draft 是一次草稿写入的完整内容；Engine=ai 时 JobID 必填。
type Draft struct {
	Text       string
	SourceText string
	Engine     string
	JobID      string
	At         time.Time
}

// Seq 是并发写条件：行标识 + 版本，可选再核对已审源哈希。
type Seq struct {
	RowToken   string
	Version    int64
	SourceHash string
}

func (q Seq) any() bool { return q.RowToken != "" && q.Version > 0 }

// Store 是 sys_localization 的唯一访问单元；所有方法都要求调用方已在工程 RLS 事务内。
type Store struct{ db *gorm.DB }

// NewStore 由组合根显式构造。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// GetTx 读单个槽位；不存在返回 ErrNotFound。
func (s *Store) GetTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot) (Row, error) {
	if err := slot.validate(); err != nil {
		return Row{}, err
	}
	var row Row
	q := tx.WithContext(ctx).Where("project_id = ? AND entity_type = ? AND entity_id = ? AND slot_path = ? AND lang = ?",
		projectID, slot.EntityType, slot.EntityID, slot.SlotPath, slot.Lang)
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Row{}, ErrNotFound
	}
	return row, err
}

// Query 是列表条件；EntityIDs 为空表示不限实体。
type Query struct {
	EntityType   string
	EntityIDs    []string
	SlotPath     string
	Lang         string
	ApprovedOnly bool
}

// ListTx 按条件读取槽位行，按实体与槽位路径排序。
func (s *Store) ListTx(ctx context.Context, tx *gorm.DB, projectID string, q Query) ([]Row, error) {
	db := tx.WithContext(ctx).Where("project_id = ?", projectID)
	if q.EntityType != "" {
		db = db.Where("entity_type = ?", q.EntityType)
	}
	if len(q.EntityIDs) > 0 {
		db = db.Where("entity_id IN ?", q.EntityIDs)
	}
	if q.SlotPath != "" {
		db = db.Where("slot_path = ?", q.SlotPath)
	}
	if q.Lang != "" {
		db = db.Where("lang = ?", q.Lang)
	}
	if q.ApprovedOnly {
		db = db.Where("approved_text IS NOT NULL")
	}
	var rows []Row
	err := db.Order("entity_id ASC, slot_path ASC, lang ASC").Find(&rows).Error
	return rows, err
}

// InsertApprovedTx 首次人工保存：预期不存在，唯一冲突转 ErrConflict，不做覆盖式 upsert。
func (s *Store) InsertApprovedTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, in Approved) (Row, error) {
	if err := slot.validate(); err != nil {
		return Row{}, err
	}
	hash, err := SourceHash(in.SourceText, slot.FieldKind)
	if err != nil {
		return Row{}, err
	}
	if err := ValidateValue(FieldSpec{Kind: slot.FieldKind}, in.Text); err != nil {
		return Row{}, err
	}
	engine, err := normalizeEngine(in.Engine)
	if err != nil {
		return Row{}, err
	}
	now := nonZero(in.At)
	row := Row{
		ProjectID: projectID, EntityType: slot.EntityType, EntityID: slot.EntityID,
		SlotPath: slot.SlotPath, Lang: slot.Lang, FieldKind: string(slot.FieldKind),
		ApprovedText: strPtr(in.Text), ApprovedSourceHash: strPtr(hash),
		ApprovedSourceText: strPtr(in.SourceText), ApprovedEngine: strPtr(engine),
		ApprovedAt: &now, RowToken: uuid.NewString(), Version: 1, UpdateTime: now,
	}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		if database.IsUniqueViolation(err) {
			return Row{}, ErrConflict
		}
		return Row{}, err
	}
	return row, nil
}

// WriteApprovedTx 已有行人工保存：以 token + version（可加源哈希）为条件，写完整已审侧并清空草稿侧。
func (s *Store) WriteApprovedTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, seq Seq, in Approved) (Row, error) {
	if err := slot.validate(); err != nil {
		return Row{}, err
	}
	if !seq.any() {
		return Row{}, fmt.Errorf("%w: overwriting an existing row requires row_token and version", ErrConflict)
	}
	hash, err := SourceHash(in.SourceText, slot.FieldKind)
	if err != nil {
		return Row{}, err
	}
	if err := ValidateValue(FieldSpec{Kind: slot.FieldKind}, in.Text); err != nil {
		return Row{}, err
	}
	engine, err := normalizeEngine(in.Engine)
	if err != nil {
		return Row{}, err
	}
	now := nonZero(in.At)
	updates := map[string]any{
		"approved_text":        in.Text,
		"approved_source_hash": hash,
		"approved_source_text": in.SourceText,
		"approved_engine":      engine,
		"approved_at":          now,
		"draft_text":           nil,
		"draft_source_hash":    nil,
		"draft_engine":         nil,
		"draft_job_id":         nil,
		"draft_updated_at":     nil,
		"version":              gorm.Expr("version + 1"),
		"update_time":          now,
	}
	q := s.conditional(tx.WithContext(ctx), projectID, slot, seq)
	res := q.Updates(updates)
	if res.Error != nil {
		return Row{}, res.Error
	}
	if res.RowsAffected == 0 {
		return Row{}, ErrConflict
	}
	return s.GetTx(ctx, tx, projectID, slot)
}

// ApproveDraftTx 审核草稿：核对 token + version + 草稿源哈希后提升为已审侧并清空草稿。
func (s *Store) ApproveDraftTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, seq Seq, sourceText, engine string, at time.Time) (Row, error) {
	if err := slot.validate(); err != nil {
		return Row{}, err
	}
	if !seq.any() || strings.TrimSpace(seq.SourceHash) == "" {
		return Row{}, fmt.Errorf("%w: approving a draft requires row_token, version and draft source hash", ErrConflict)
	}
	hash, err := SourceHash(sourceText, slot.FieldKind)
	if err != nil {
		return Row{}, err
	}
	// 草稿必须与当前原文一致：草稿侧哈希既不能过期（seq.SourceHash），
	// 也要与本次提交的原文哈希相同，否则视为源已变、打回冲突。
	if seq.SourceHash != hash {
		return Row{}, ErrConflict
	}
	eng, err := normalizeEngine(engine)
	if err != nil {
		return Row{}, err
	}
	now := nonZero(at)
	updates := map[string]any{
		"approved_text":        gorm.Expr("draft_text"),
		"approved_source_hash": gorm.Expr("draft_source_hash"),
		"approved_source_text": sourceText,
		"approved_engine":      eng,
		"approved_at":          now,
		"draft_text":           nil,
		"draft_source_hash":    nil,
		"draft_engine":         nil,
		"draft_job_id":         nil,
		"draft_updated_at":     nil,
		"version":              gorm.Expr("version + 1"),
		"update_time":          now,
	}
	// 条件里只核对 token + version：seq 的 SourceHash 是草稿侧哈希，不能拿来比已审侧。
	cond := Seq{RowToken: seq.RowToken, Version: seq.Version}
	q := s.conditional(tx.WithContext(ctx), projectID, slot, cond).Where("draft_text IS NOT NULL AND draft_source_hash = ?", hash)
	res := q.Updates(updates)
	if res.Error != nil {
		return Row{}, res.Error
	}
	if res.RowsAffected == 0 {
		return Row{}, ErrConflict
	}
	return s.GetTx(ctx, tx, projectID, slot)
}

// InsertDraftTx 首次 AI/人工草稿：预期不存在，approached 侧保持为空。
func (s *Store) InsertDraftTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, in Draft) (Row, error) {
	if err := slot.validate(); err != nil {
		return Row{}, err
	}
	hash, err := SourceHash(in.SourceText, slot.FieldKind)
	if err != nil {
		return Row{}, err
	}
	if err := ValidateValue(FieldSpec{Kind: slot.FieldKind}, in.Text); err != nil {
		return Row{}, err
	}
	engine, err := normalizeEngine(in.Engine)
	if err != nil {
		return Row{}, err
	}
	if engine == EngineAI && strings.TrimSpace(in.JobID) == "" {
		return Row{}, errors.New("l10n: AI draft requires a job id")
	}
	if engine != EngineAI && strings.TrimSpace(in.JobID) != "" {
		return Row{}, errors.New("l10n: non-AI draft must not carry a job id")
	}
	now := nonZero(in.At)
	row := Row{
		ProjectID: projectID, EntityType: slot.EntityType, EntityID: slot.EntityID,
		SlotPath: slot.SlotPath, Lang: slot.Lang, FieldKind: string(slot.FieldKind),
		DraftText: strPtr(in.Text), DraftSourceHash: strPtr(hash), DraftEngine: strPtr(engine),
		DraftUpdatedAt: &now, RowToken: uuid.NewString(), Version: 1, UpdateTime: now,
	}
	if engine == EngineAI {
		row.DraftJobID = strPtr(in.JobID)
	}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		if database.IsUniqueViolation(err) {
			return Row{}, ErrConflict
		}
		return Row{}, err
	}
	return row, nil
}

// WriteDraftTx 覆盖已有草稿：条件 token + version，保留已审侧。
func (s *Store) WriteDraftTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, seq Seq, in Draft) (Row, error) {
	if err := slot.validate(); err != nil {
		return Row{}, err
	}
	if !seq.any() {
		return Row{}, fmt.Errorf("%w: overwriting an existing draft requires row_token and version", ErrConflict)
	}
	hash, err := SourceHash(in.SourceText, slot.FieldKind)
	if err != nil {
		return Row{}, err
	}
	if err := ValidateValue(FieldSpec{Kind: slot.FieldKind}, in.Text); err != nil {
		return Row{}, err
	}
	engine, err := normalizeEngine(in.Engine)
	if err != nil {
		return Row{}, err
	}
	var job any
	if engine == EngineAI {
		if strings.TrimSpace(in.JobID) == "" {
			return Row{}, errors.New("l10n: AI draft requires a job id")
		}
		job = in.JobID
	}
	now := nonZero(in.At)
	updates := map[string]any{
		"draft_text":        in.Text,
		"draft_source_hash": hash,
		"draft_engine":      engine,
		"draft_job_id":      job,
		"draft_updated_at":  now,
		"version":           gorm.Expr("version + 1"),
		"update_time":       now,
	}
	res := s.conditional(tx.WithContext(ctx), projectID, slot, seq).Updates(updates)
	if res.Error != nil {
		return Row{}, res.Error
	}
	if res.RowsAffected == 0 {
		return Row{}, ErrConflict
	}
	return s.GetTx(ctx, tx, projectID, slot)
}

// Side 指定要清空的一侧。
type Side string

const (
	SideApproved Side = "approved"
	SideDraft    Side = "draft"
)

// ClearTx 清空一侧；两侧皆空时整行删除（DDL 要求非空侧至少一侧）。
func (s *Store) ClearTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, seq Seq, side Side) error {
	if err := slot.validate(); err != nil {
		return err
	}
	if !seq.any() {
		return fmt.Errorf("%w: clearing requires row_token and version", ErrConflict)
	}
	current, err := s.GetTx(ctx, tx, projectID, slot)
	if err != nil {
		return err
	}
	if current.RowToken != seq.RowToken || current.Version != seq.Version {
		return ErrConflict
	}
	var other *string
	var clear map[string]any
	switch side {
	case SideApproved:
		other = current.DraftText
		clear = map[string]any{
			"approved_text": nil, "approved_source_hash": nil, "approved_source_text": nil,
			"approved_engine": nil, "approved_at": nil,
		}
	case SideDraft:
		other = current.ApprovedText
		clear = map[string]any{
			"draft_text": nil, "draft_source_hash": nil, "draft_engine": nil,
			"draft_job_id": nil, "draft_updated_at": nil,
		}
	default:
		return fmt.Errorf("%w: unknown side %q", ErrInvalidKey, side)
	}
	now := time.Now()
	if other == nil {
		return s.DeleteTx(ctx, tx, projectID, slot, seq)
	}
	clear["version"] = gorm.Expr("version + 1")
	clear["update_time"] = now
	cond := Seq{RowToken: seq.RowToken, Version: seq.Version}
	res := s.conditional(tx.WithContext(ctx), projectID, slot, cond).Updates(clear)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}

// DeleteTx 条件删除整行。
func (s *Store) DeleteTx(ctx context.Context, tx *gorm.DB, projectID string, slot Slot, seq Seq) error {
	if err := slot.validate(); err != nil {
		return err
	}
	if !seq.any() {
		return fmt.Errorf("%w: deleting requires row_token and version", ErrConflict)
	}
	cond := Seq{RowToken: seq.RowToken, Version: seq.Version}
	res := s.conditional(tx.WithContext(ctx), projectID, slot, cond).Delete(&Row{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}

// TMHit 是翻译记忆命中的一条历史译文。
type TMHit struct {
	Text       string
	SourceText string
	EntityType string
	EntityID   string
	SlotPath   string
	ApprovedAt time.Time
}

// TranslationMemoryTx 按已审源哈希取同语言历史译文，按最近审核时间优先。
func (s *Store) TranslationMemoryTx(ctx context.Context, tx *gorm.DB, projectID, sourceHash, lang string, limit int) ([]TMHit, error) {
	if strings.TrimSpace(sourceHash) == "" || strings.TrimSpace(lang) == "" {
		return nil, fmt.Errorf("%w: translation memory requires source hash and lang", ErrInvalidKey)
	}
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	var rows []Row
	err := tx.WithContext(ctx).
		Where("project_id = ? AND approved_source_hash = ? AND lang = ? AND approved_text IS NOT NULL", projectID, sourceHash, lang).
		Order("approved_at DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]TMHit, 0, len(rows))
	for _, r := range rows {
		if r.ApprovedText == nil {
			continue
		}
		hit := TMHit{Text: *r.ApprovedText, EntityType: r.EntityType, EntityID: r.EntityID, SlotPath: r.SlotPath}
		if r.ApprovedSourceText != nil {
			hit.SourceText = *r.ApprovedSourceText
		}
		if r.ApprovedAt != nil {
			hit.ApprovedAt = *r.ApprovedAt
		}
		out = append(out, hit)
	}
	return out, nil
}

// TranslationMemoryBatchTx 批量按已审源哈希取同语言历史译文，每个哈希按最近审核时间优先返回至多 limit 条。
func (s *Store) TranslationMemoryBatchTx(ctx context.Context, tx *gorm.DB, projectID string, hashes []string, lang string, limit int) (map[string][]TMHit, error) {
	out := make(map[string][]TMHit)
	if strings.TrimSpace(lang) == "" {
		return out, fmt.Errorf("%w: translation memory requires lang", ErrInvalidKey)
	}
	seen := make(map[string]struct{}, len(hashes))
	uniq := make([]string, 0, len(hashes))
	for _, h := range hashes {
		v := strings.TrimSpace(h)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		uniq = append(uniq, v)
	}
	if len(uniq) == 0 {
		return out, nil
	}
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	ranked := tx.WithContext(ctx).Model(&Row{}).
		Select("project_id, entity_type, entity_id, slot_path, lang, approved_text, approved_source_hash, approved_source_text, approved_at, ROW_NUMBER() OVER (PARTITION BY approved_source_hash ORDER BY approved_at DESC) AS _rn").
		Where("project_id = ? AND approved_source_hash IN ? AND lang = ? AND approved_text IS NOT NULL", projectID, uniq, lang)
	var rows []Row
	err := tx.WithContext(ctx).Table("(?) AS ranked", ranked).
		Where("_rn <= ?", limit).
		Order("approved_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.ApprovedText == nil || r.ApprovedSourceHash == nil {
			continue
		}
		h := *r.ApprovedSourceHash
		hit := TMHit{Text: *r.ApprovedText, EntityType: r.EntityType, EntityID: r.EntityID, SlotPath: r.SlotPath}
		if r.ApprovedSourceText != nil {
			hit.SourceText = *r.ApprovedSourceText
		}
		if r.ApprovedAt != nil {
			hit.ApprovedAt = *r.ApprovedAt
		}
		out[h] = append(out[h], hit)
	}
	return out, nil
}

func (s *Store) conditional(db *gorm.DB, projectID string, slot Slot, seq Seq) *gorm.DB {
	qs := slot.where()
	db = db.Model(&Row{}).Where(qs[0], qs[1:]...).Where("project_id = ?", projectID)
	if seq.SourceHash != "" {
		db = db.Where("approved_source_hash IS NOT DISTINCT FROM ?", seq.SourceHash)
	}
	return db.Where("row_token = ? AND version = ?", seq.RowToken, seq.Version)
}

const (
	EngineManual = "manual"
	EngineAI     = "ai"
	EngineImport = "import"
	EnginePO     = "po"
)

func normalizeEngine(engine string) (string, error) {
	switch strings.TrimSpace(engine) {
	case EngineManual:
		return EngineManual, nil
	case EngineAI:
		return EngineAI, nil
	case EngineImport:
		return EngineImport, nil
	case EnginePO:
		return EnginePO, nil
	case "":
		return EngineManual, nil
	}
	return "", fmt.Errorf("l10n: unsupported translation engine %q", engine)
}

func strPtr(v string) *string { return &v }

func nonZero(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t
}
