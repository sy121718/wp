package l10n

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// SnapshotEntry 是冻结快照中的一条已审译文。
type SnapshotEntry struct {
	EntityType string
	EntityID   string
	SlotPath   string
	Lang       string
	FieldKind  FieldKind
	Text       string
	SourceHash string
}

// Snapshot 是构建期只读的译文冻结集：一经构造不再变化，构建全过程只读它。
// 草稿侧永不进入快照，因此草稿不可能出现在线上产物里。
type Snapshot struct {
	entries map[string]SnapshotEntry
	digest  string
}

// NewSnapshot 用已审行构造快照；没有已审值的行被忽略。
func NewSnapshot(rows []Row) *Snapshot {
	entries := make(map[string]SnapshotEntry, len(rows))
	for _, r := range rows {
		if r.ApprovedText == nil {
			continue
		}
		entry := SnapshotEntry{
			EntityType: r.EntityType,
			EntityID:   r.EntityID,
			SlotPath:   r.SlotPath,
			Lang:       r.Lang,
			FieldKind:  FieldKind(r.FieldKind),
			Text:       *r.ApprovedText,
		}
		if r.ApprovedSourceHash != nil {
			entry.SourceHash = *r.ApprovedSourceHash
		}
		entries[snapshotKey(r.EntityType, r.EntityID, r.SlotPath, r.Lang)] = entry
	}
	s := &Snapshot{entries: entries}
	s.digest = s.computeDigest()
	return s
}

// Size 返回快照条目数。
func (s *Snapshot) Size() int {
	if s == nil {
		return 0
	}
	return len(s.entries)
}

// Digest 是快照内容的稳定摘要，用于构建依赖与确定性校验。
func (s *Snapshot) Digest() string {
	if s == nil {
		return ""
	}
	return s.digest
}

// Lookup 取一条已审译文。
func (s *Snapshot) Lookup(entityType, entityID, slotPath, lang string) (SnapshotEntry, bool) {
	if s == nil {
		return SnapshotEntry{}, false
	}
	entry, ok := s.entries[snapshotKey(entityType, entityID, slotPath, lang)]
	return entry, ok
}

// Text 是构建期取词入口：命中已审译文返回它，否则返回 fallback（主语言原文）。
func (s *Snapshot) Text(entityType, entityID, slotPath, lang, fallback string) string {
	if entry, ok := s.Lookup(entityType, entityID, slotPath, lang); ok && entry.Text != "" {
		return entry.Text
	}
	return fallback
}

func (s *Snapshot) computeDigest() string {
	keys := make([]string, 0, len(s.entries))
	for key := range s.entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, key := range keys {
		entry := s.entries[key]
		h.Write([]byte(key))
		h.Write([]byte{31})
		h.Write([]byte(entry.Text))
		h.Write([]byte{31})
		h.Write([]byte(entry.SourceHash))
		h.Write([]byte{31})
		h.Write([]byte(entry.FieldKind))
		h.Write([]byte{10})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func snapshotKey(entityType, entityID, slotPath, lang string) string {
	sep := string(rune(31))
	return strings.Join([]string{entityType, entityID, slotPath, lang}, sep)
}
