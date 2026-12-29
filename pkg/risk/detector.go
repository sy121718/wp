package risk

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Signals 的边缘字段仅接受可信网关清洗过的结果。客户端自述只参与弱关联。
type Signals struct {
	IP, Fingerprint, Provider, UserAgent, Language string
	BotScore                                       int
	CRS                                            bool
}

// Decision 不缓存输入，执行动作由调用方按当前策略决定。
type Decision struct {
	Throttle    bool
	Reasons     []string
	Fingerprint string
	finish      func(int)
}

// Finish 只计一次下游明确拒绝。限流本身、网络失败和系统故障均不构成负反馈。
func (d Decision) Finish(status int) {
	if d.finish != nil {
		d.finish(status)
	}
}

const (
	shardCount  = 32
	sourceLimit = 512
	actorLimit  = 8
)

type digest [16]byte

// Detector 按分钟隔离状态，分片独立惰性换代。每片满时按插入顺序覆盖。
// 没有跨进程共享的身份，也不替代已有的限流和授权。
type Detector struct {
	key          [32]byte
	shards       [shardCount]shard
	observations [shardCount]shard
}

type shard struct {
	mu      sync.Mutex
	minute  int64
	sources map[digest]*source
	order   []digest
	cursor  int
}

type source struct {
	attempts, failures int
	actors             [actorLimit]actor
	used, next         int
}

type actor struct {
	key                digest
	attempts, failures int
}

func NewDetector() *Detector {
	d := &Detector{}
	rand.Read(d.key[:])
	return d
}

// 分量带长度前缀，避免项目、站点等相邻字段的边界混淆。
func (d *Detector) digest(minute int64, fields ...string) digest {
	h := hmac.New(sha256.New, d.key[:])
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(minute))
	h.Write(buf[:])
	for _, f := range fields {
		binary.BigEndian.PutUint64(buf[:], uint64(len(f)))
		h.Write(buf[:])
		h.Write([]byte(f))
	}
	return digest(h.Sum(nil)[:16])
}

func (s *shard) get(minute int64, key digest) *source {
	if s.sources == nil || minute > s.minute {
		s.minute = minute
		s.sources = make(map[digest]*source)
		s.order = s.order[:0]
		s.cursor = 0
	}
	// 跨分钟迟到的请求不能抹掉新桶。
	if minute < s.minute {
		return &source{}
	}
	if src := s.sources[key]; src != nil {
		return src
	}
	if len(s.order) < sourceLimit {
		s.order = append(s.order, key)
	} else {
		delete(s.sources, s.order[s.cursor])
		s.order[s.cursor] = key
		s.cursor = (s.cursor + 1) % sourceLimit
	}
	src := &source{}
	s.sources[key] = src
	return src
}

func (s *source) track(key digest) *actor {
	for i := 0; i < s.used; i++ {
		if s.actors[i].key == key {
			return &s.actors[i]
		}
	}
	a := &s.actors[s.next]
	*a = actor{key: key}
	s.next = (s.next + 1) % actorLimit
	s.used = min(s.used+1, actorLimit)
	return a
}

// Begin 仅在业务入口使用。同一出口和浏览器特征可能被多人共享，
// 因此聚合异常还需独立的本次请求证据，单个账号也不会跨来源锁定。
func (d *Detector) Begin(now time.Time, action Action, sub Subject, in Signals) Decision {
	var out Decision
	ip, err := netip.ParseAddr(in.IP)
	if err != nil || ip.IsUnspecified() || action == "" {
		return out
	}
	minute := now.Unix() / 60
	key := d.digest(minute, "source", string(action), sub.Project, sub.Site, ip.Unmap().String(),
		in.Provider, in.Fingerprint, in.UserAgent, in.Language)
	out.Fingerprint = hex.EncodeToString(key[:])
	login := action == AdminLogin || action == SiteLogin
	name := strings.TrimSpace(sub.Account)
	if login || action == Register {
		name = strings.ToLower(name)
	}
	var id digest
	identified := name != "" || sub.Session != ""
	if name != "" {
		id = d.digest(minute, "account", string(action), sub.Project, sub.Site, name)
	} else if identified {
		id = d.digest(minute, "session", sub.Session)
	}

	// 横向关联仅用于观察，不参与限流。各维度独立持锁，无嵌套。
	network := d.digest(minute, "network", string(action), sub.Project, sub.Site, ip.Unmap().String())
	n := &d.observations[int(network[0])%shardCount]
	n.mu.Lock()
	profiles := n.get(minute, network)
	profiles.track(key)
	if profiles.used >= 4 {
		out.Reasons = append(out.Reasons, "ip_profiles")
	}
	n.mu.Unlock()

	var account *source
	acc := &d.observations[int(id[0])%shardCount]
	if name != "" {
		acc.mu.Lock()
		account = acc.get(minute, id)
		if account.failures >= 5 && account.used >= 2 {
			out.Reasons = append(out.Reasons, "account_sources")
		}
		acc.mu.Unlock()
	}

	// 注册使用可信访客会话关联轮换的邮箱，账号维度仍独立观察。
	if action == Register && sub.Session != "" {
		id = d.digest(minute, "registration", sub.Session)
	}
	b := &d.shards[int(key[0])%shardCount]
	b.mu.Lock()
	defer b.mu.Unlock()
	src := b.get(minute, key)
	src.attempts++
	var current *actor
	if identified {
		current = src.track(id)
		current.attempts++
	}

	var once sync.Once
	out.finish = func(status int) {
		once.Do(func() {
			switch status {
			case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
			case http.StatusConflict, http.StatusUnprocessableEntity:
				if login {
					return
				}
			default:
				return
			}
			if account != nil {
				acc.mu.Lock()
				account.track(network)
				account.failures++
				acc.mu.Unlock()
			}
			b.mu.Lock()
			defer b.mu.Unlock()
			src.failures++
			// 延迟响应不可写入已被下一个主体复用的槽。
			if current != nil && current.key == id {
				current.failures++
			}
		})
	}
	out.classify(action, src, current, in)
	return out
}

// classify 在来源分片锁内读取本次计数。同账号失败、短时密集操作、
// 跨账号失败分别判断，边缘与规则信号均不能单独触发处置。
func (out *Decision) classify(action Action, src *source, current *actor, in Signals) {
	low := (in.Provider == "cloudflare" && in.BotScore >= 1 && in.BotScore <= 10) || (in.Provider == "edgeone" && in.BotScore == 1)
	if low {
		out.Reasons = append(out.Reasons, "edge_bot")
	}
	if in.CRS {
		out.Reasons = append(out.Reasons, "crs")
	}
	if src.attempts >= 12 {
		out.Reasons = append(out.Reasons, "source_rate")
	}
	if src.failures >= 5 {
		out.Reasons = append(out.Reasons, "source_failures")
	}
	if src.used >= 6 {
		out.Reasons = append(out.Reasons, "actor_fanout")
	}
	if current != nil {
		if current.failures >= 5 || (action == Register && current.failures >= 4) {
			out.Reasons = append(out.Reasons, "actor_failures")
		}
		if current.attempts >= 12 {
			out.Reasons = append(out.Reasons, "actor_rate")
		}
		out.Throttle = ((action == AdminLogin || action == SiteLogin) && current.failures >= 5) ||
			(action == Register && current.failures >= 4 && (low || in.CRS)) ||
			(current.attempts >= 12 && (low || in.CRS || current.failures >= 8))
	}
	if src.used >= 6 && src.failures >= 8 && (low || in.CRS) {
		out.Throttle = true
	}
}
