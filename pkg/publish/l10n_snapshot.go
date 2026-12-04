package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// L10nRow 是冻结进发布计划的一行生效译文（只来自 approved_text）。
type L10nRow struct {
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	SlotPath   string `json:"slotPath"`
	Lang       string `json:"lang"`
	FieldKind  string `json:"fieldKind"`
	Text       string `json:"text"`
	SourceHash string `json:"sourceHash"`
}

// L10nSnapshot 是发布期冻结的实体译文集合：编译全过程只读这份快照，
// 草稿侧永不进入。Digest 覆盖全部行，用于确定性与变更判定。
type L10nSnapshot struct {
	Digest string    `json:"digest"`
	Rows   []L10nRow `json:"rows"`
}

// I18nSnapshot 是发布期冻结的系统词条版本。
type I18nSnapshot struct {
	Revision int64  `json:"revision"`
	Digest   string `json:"digest,omitempty"`
}

// Clone 深拷贝。
func (s *I18nSnapshot) Clone() *I18nSnapshot {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

// NewL10nSnapshot 归一化并冻结译文行。
func NewL10nSnapshot(rows []L10nRow) *L10nSnapshot {
	base := &L10nSnapshot{Rows: rows}
	s := base.Normalize()
	if s == nil {
		return nil
	}
	s.Digest = s.computeDigest()
	return s
}

// Normalize 复制、排序并去重；空集合返回 nil。
func (s *L10nSnapshot) Normalize() *L10nSnapshot {
	if s == nil || len(s.Rows) == 0 {
		return nil
	}
	rows := make([]L10nRow, 0, len(s.Rows))
	seen := make(map[string]bool, len(s.Rows))
	for _, row := range s.Rows {
		row.EntityType = strings.TrimSpace(row.EntityType)
		row.EntityID = strings.TrimSpace(row.EntityID)
		row.SlotPath = strings.TrimSpace(row.SlotPath)
		row.Lang = strings.TrimSpace(row.Lang)
		row.FieldKind = strings.TrimSpace(row.FieldKind)
		if row.EntityType == "" || row.EntityID == "" || row.SlotPath == "" || row.Lang == "" || row.Text == "" {
			continue
		}
		key := strings.Join([]string{row.EntityType, row.EntityID, row.SlotPath, row.Lang}, string(rune(31)))
		if seen[key] {
			continue
		}
		seen[key] = true
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil
	}
	sort.Slice(rows, func(i, j int) bool {
		return lessL10nRow(rows[i], rows[j])
	})
	return &L10nSnapshot{Rows: rows, Digest: s.Digest}
}

// Clone 深拷贝。
func (s *L10nSnapshot) Clone() *L10nSnapshot {
	if s == nil {
		return nil
	}
	out := &L10nSnapshot{Digest: s.Digest, Rows: make([]L10nRow, len(s.Rows))}
	copy(out.Rows, s.Rows)
	return out
}

// Len 返回行数。
func (s *L10nSnapshot) Len() int {
	if s == nil {
		return 0
	}
	return len(s.Rows)
}

// Hash 返回冻结摘要；行内容参与计算，外部注入的 Digest 不参与。
func (s *L10nSnapshot) Hash() string {
	n := s.Normalize()
	if n == nil {
		return ""
	}
	return n.computeDigest()
}

func (s *L10nSnapshot) computeDigest() string {
	var b strings.Builder
	for _, row := range s.Rows {
		b.WriteString(row.EntityType)
		b.WriteByte(31)
		b.WriteString(row.EntityID)
		b.WriteByte(31)
		b.WriteString(row.SlotPath)
		b.WriteByte(31)
		b.WriteString(row.Lang)
		b.WriteByte(31)
		b.WriteString(row.FieldKind)
		b.WriteByte(31)
		b.WriteString(row.SourceHash)
		b.WriteByte(31)
		b.WriteString(row.Text)
		b.WriteByte(10)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func lessL10nRow(a, b L10nRow) bool {
	if c := strings.Compare(a.EntityType, b.EntityType); c != 0 {
		return c < 0
	}
	if c := strings.Compare(a.EntityID, b.EntityID); c != 0 {
		return c < 0
	}
	if c := strings.Compare(a.SlotPath, b.SlotPath); c != 0 {
		return c < 0
	}
	return strings.Compare(a.Lang, b.Lang) < 0
}

// Fingerprint 给发布记录用的一行摘要，便于日志与对比。
func (r L10nRow) Fingerprint() string {
	return r.EntityType + "/" + r.EntityID + "/" + r.SlotPath + "/" + r.Lang + "/" + r.FieldKind + "/" + r.SourceHash
}
