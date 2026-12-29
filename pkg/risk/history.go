package risk

import (
	"encoding/hex"
	"sync"
)

// Features 的各项互相独立。只观察历史时无需开启评分。
type Features struct {
	Reputation, Windows, Correlation, Scoring bool
}

// Configure 仅在装配期调用，开始接收请求后配置保持不变。
func (d *Detector) Configure(f Features) {
	d.features = f
	d.history = nil
	if f.Windows || f.Reputation {
		d.history = new([shardCount]historyShard)
	}
}

func (d *Detector) Shared() bool { return d != nil && d.store != nil }

// 窗口为当前分钟和此前四分钟。信誉只覆盖本次登录的账号和设备画像，
// 每十五分钟轮换一次摘要，仅查看当前与前一段，不建立长期设备 ID。
type historyKeys struct {
	windows    [5]digest
	reputation [2]digest
}

type historyShard struct {
	mu     sync.Mutex
	data   map[digest]outcomes
	order  []digest
	cursor int
}
type outcomes struct{ good, bad int }

// 本地镜像有硬容量。时间已越界的摘要不再被读，迟到结果只能更新其原时间段。
func (d *Detector) outcomes(k digest, delta outcomes) outcomes {
	s := &d.history[int(k[0])%shardCount]
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.data[k]
	if delta == (outcomes{}) {
		return v
	}
	if !ok {
		if s.data == nil {
			s.data = make(map[digest]outcomes)
		}
		if len(s.order) < sourceLimit {
			s.order = append(s.order, k)
		} else {
			delete(s.data, s.order[s.cursor])
			s.order[s.cursor] = k
			s.cursor = (s.cursor + 1) % sourceLimit
		}
	}
	v.good += delta.good
	v.bad += delta.bad
	s.data[k] = v
	return v
}

func (d *Detector) readHistory(minute int64, action Action, sub Subject, ip, name string, in Signals, b *Bucket, c *Counts) historyKeys {
	var h historyKeys
	if d.history == nil {
		return h
	}
	// 有可辨主体时才关联窗口，避免共享出口上的其他账号影响当前账号。
	kind, id := "account", name
	if id == "" || action == Register && sub.Session != "" {
		kind, id = "session", sub.Session
	}
	if id == "" {
		return h
	}
	fields := []string{"window", string(action), sub.Project, sub.Site, kind, id, ip, in.Provider, in.Fingerprint, in.UserAgent, in.Language}
	if d.features.Windows {
		for i := range h.windows {
			k := d.digest(minute-int64(i), fields...)
			h.windows[i] = k
			if i > 0 {
				c.Previous[i-1] = d.outcomes(k, outcomes{}).bad
			}
			if d.Shared() {
				b.Windows[i] = hex.EncodeToString(k[:])
			}
		}
	}
	if d.features.Reputation && (action == AdminLogin || action == SiteLogin) && name != "" && (in.UserAgent != "" || in.Fingerprint != "") {
		fields[0] = "reputation"
		for i := range h.reputation {
			k := d.digest(minute/15-int64(i), fields...)
			h.reputation[i] = k
			v := d.outcomes(k, outcomes{})
			c.Good += v.good
			c.Bad += v.bad
			if d.Shared() {
				b.Reputation[i] = hex.EncodeToString(k[:])
			}
		}
	}
	return h
}

func (d *Detector) remember(h historyKeys, success bool) {
	if h.windows[0] != (digest{}) && !success {
		d.outcomes(h.windows[0], outcomes{bad: 1})
	}
	if h.reputation[0] != (digest{}) {
		delta := outcomes{bad: 1}
		if success {
			delta = outcomes{good: 1}
		}
		d.outcomes(h.reputation[0], delta)
	}
}

// 评分与原有硬限流相互独立。历史各维度可能来自同一事件，取最大值，
// 必须同时存在本次请求的独立证据才可建议追加验证。
func (out *Decision) evaluate(f Features, action Action, c Counts, evidence bool) {
	if f == (Features{}) {
		return
	}
	history := 0
	if f.Windows {
		weighted := 0
		for i, n := range c.Previous {
			weighted += n * (4 - i)
		}
		if weighted >= 4 {
			out.Reasons = append(out.Reasons, "window_failures")
			history = min(60, weighted*15/4)
		}
	}
	if f.Reputation && c.Bad >= 4 && c.Bad > 2*c.Good {
		out.Reasons = append(out.Reasons, "device_failures")
		history = max(history, 45)
	}
	if f.Correlation {
		if c.FailedActors >= 3 && c.Failures >= 5 {
			out.Reasons = append(out.Reasons, "source_accounts")
			history = max(history, 45)
		}
		if c.AccountFailures >= 3 && c.Networks >= 2 && c.ActorFailures >= 1 {
			out.Reasons = append(out.Reasons, "account_networks")
			history = max(history, 45)
		}
	}
	if !f.Scoring {
		return
	}
	if c.ActorFailures > 0 {
		out.Reasons = append(out.Reasons, "actor_retries")
		history = max(history, min(60, c.ActorFailures*15))
	}
	out.Score = history
	if evidence {
		out.Score += 25
	}
	if c.ActorAttempts >= 12 {
		out.Score += 15
	}
	out.Challenge = action == AdminLogin && evidence && history >= 45 && !out.Throttle
}
