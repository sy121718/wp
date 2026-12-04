package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// RedirectMove 是一次发布激活要写出的旧路径 → 新路径 301。
type RedirectMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RedirectPlan 冻结本批激活要写出的重定向集合；构建期生成，激活期只读。
type RedirectPlan struct {
	Digest string         `json:"digest"`
	Moves  []RedirectMove `json:"moves"`
}

// NewRedirectPlan 去空、去自环、去重并按 from 排序；无有效移动时返回 nil。
func NewRedirectPlan(moves []RedirectMove) *RedirectPlan {
	list := make([]RedirectMove, 0, len(moves))
	seen := make(map[string]bool, len(moves))
	for _, m := range moves {
		from := strings.TrimSpace(m.From)
		to := strings.TrimSpace(m.To)
		if from == "" || to == "" || from == to || seen[from] {
			continue
		}
		seen[from] = true
		list = append(list, RedirectMove{From: from, To: to})
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].From < list[j].From })
	p := &RedirectPlan{Moves: list}
	p.Digest = p.computeDigest()
	return p
}

func (p *RedirectPlan) computeDigest() string {
	if p == nil {
		return ""
	}
	h := sha256.New()
	sep := string(rune(31))
	for _, m := range p.Moves {
		h.Write([]byte(m.From))
		h.Write([]byte(sep))
		h.Write([]byte(m.To))
		h.Write([]byte(string(rune(10))))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Clone 深拷贝；nil 安全。
func (p *RedirectPlan) Clone() *RedirectPlan {
	if p == nil {
		return nil
	}
	out := &RedirectPlan{Digest: p.Digest, Moves: make([]RedirectMove, len(p.Moves))}
	copy(out.Moves, p.Moves)
	return out
}

// Len 返回重定向条数。
func (p *RedirectPlan) Len() int {
	if p == nil {
		return 0
	}
	return len(p.Moves)
}

// Hash 返回重定向计划摘要。
func (p *RedirectPlan) Hash() string {
	if p == nil {
		return ""
	}
	if p.Digest == "" {
		p.Digest = p.computeDigest()
	}
	return p.Digest
}

// MoveOf 查 from 对应的移动。
func (p *RedirectPlan) MoveOf(from string) (RedirectMove, bool) {
	if p == nil || strings.TrimSpace(from) == "" {
		return RedirectMove{}, false
	}
	for _, m := range p.Moves {
		if m.From == from {
			return m, true
		}
	}
	return RedirectMove{}, false
}

// Edges 转成预检用的有向边。
func (p *RedirectPlan) Edges() []RedirectEdge {
	if p == nil {
		return nil
	}
	out := make([]RedirectEdge, 0, len(p.Moves))
	for _, m := range p.Moves {
		out = append(out, RedirectEdge{From: m.From, To: m.To})
	}
	return out
}
