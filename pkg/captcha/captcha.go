package captcha

import (
	"container/heap"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

type CaptchaType string

const (
	TypeDigit        CaptchaType = "digit"
	TypeAlphanumeric CaptchaType = "alphanumeric"
	TypeMath         CaptchaType = "math"
)

type Captcha struct {
	Code      string
	ExpiresAt time.Time
}

type Store interface {
	Set(id string, captcha *Captcha)
	Take(id string) *Captcha
}

type MemoryStore struct {
	mu         sync.Mutex
	entries    expiryHeap
	maxEntries int
	stopCh     chan struct{}
	stopOnce   sync.Once
}

const defaultMaxEntries = 10000

// 常用的 16 字节随机 ID 和短答案随堆节点一起保存，不让每个验证码单独持有多个小对象。
// 带前缀的 ID、自定义键和长答案按原值保存，没有长度限制。
type captchaEntry struct {
	expires time.Time
	custom  *customEntry
	key     [16]byte
	code    [7]byte
	size    uint8
}

type customEntry struct {
	id    string
	value *Captcha
}

// 仅压缩 newCaptchaID 使用的小写十六进制，防止不同大小写的 ID 相互覆盖。
func compactKey(id string) (key [16]byte, ok bool) {
	if len(id) != 2*len(key) || strings.ContainsAny(id, "ABCDEF") {
		return key, false
	}
	_, err := hex.Decode(key[:], []byte(id))
	return key, err == nil
}

type expiryHeap struct {
	items     []captchaEntry
	positions map[[16]byte]int
	custom    map[string]int
}

func (h *expiryHeap) find(id string, key [16]byte, compact bool) (int, bool) {
	if compact {
		if i, ok := h.positions[key]; ok {
			return i, true
		}
	}
	i, ok := h.custom[id]
	return i, ok
}

func (h *expiryHeap) Len() int           { return len(h.items) }
func (h *expiryHeap) Less(i, j int) bool { return h.items[i].expires.Before(h.items[j].expires) }
func (h *expiryHeap) Swap(i, j int) {
	h.items[i], h.items[j] = h.items[j], h.items[i]
	h.index(i)
	h.index(j)
}

func (h *expiryHeap) index(i int) {
	e := &h.items[i]
	if e.custom != nil {
		h.custom[e.custom.id] = i
	} else {
		h.positions[e.key] = i
	}
}

func (h *expiryHeap) Push(v any) {
	entry := v.(captchaEntry)
	if entry.custom != nil {
		if h.custom == nil {
			h.custom = make(map[string]int)
		}
	} else if h.positions == nil {
		h.positions = make(map[[16]byte]int)
	}
	h.items = append(h.items, entry)
	h.index(len(h.items) - 1)
}

func (h *expiryHeap) Pop() any {
	last := len(h.items) - 1
	entry := h.items[last]
	h.unindex(entry)
	h.items[last] = captchaEntry{}
	h.items = h.items[:last]
	return entry
}

func (h *expiryHeap) unindex(entry captchaEntry) {
	if entry.custom != nil {
		delete(h.custom, entry.custom.id)
	} else {
		delete(h.positions, entry.key)
	}
}

// 零星到期只处理堆顶。集中到期时改用原地过滤和线性建堆，避免持锁逐项调整整棵堆。
func (h *expiryHeap) expire(now time.Time) {
	const individualLimit = 32
	for removed := 0; h.Len() > 0 && h.items[0].expires.Before(now); removed++ {
		if removed == individualLimit {
			kept := 0
			for i := range h.items {
				if h.items[i].expires.Before(now) {
					h.unindex(h.items[i])
					continue
				}
				if i != kept {
					h.items[kept] = h.items[i]
					h.index(kept)
				}
				kept++
			}
			clear(h.items[kept:])
			h.items = h.items[:kept]
			heap.Init(h)
			return
		}
		heap.Pop(h)
	}
}

func NewMemoryStore() *MemoryStore {
	store := &MemoryStore{
		maxEntries: defaultMaxEntries,
		stopCh:     make(chan struct{}),
	}
	go store.cleanup()
	return store
}

// Set 保留调用方传入的指针，只有服务内部生成且未借出的答案可以内联。
func (s *MemoryStore) Set(id string, captcha *Captcha) {
	entry := captchaEntry{custom: &customEntry{id, captcha}}
	if captcha != nil {
		entry.expires = captcha.ExpiresAt
	}
	key, compact := compactKey(id)
	s.put(id, key, compact, entry)
}

func (s *MemoryStore) put(id string, key [16]byte, compact bool, entry captchaEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := &s.entries
	if i, found := h.find(id, key, compact); found {
		heap.Remove(h, i)
	} else if h.Len() >= s.maxEntries {
		h.expire(time.Now())
		if s.maxEntries > 0 && h.Len() >= s.maxEntries {
			heap.Pop(h)
		}
	}
	heap.Push(h, entry)
}

// Take 在同一临界区取走验证码，答错和过期也只允许这一次尝试。
func (s *MemoryStore) Take(id string) *Captcha {
	key, compact := compactKey(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	i, found := s.entries.find(id, key, compact)
	if !found {
		return nil
	}
	entry := heap.Remove(&s.entries, i).(captchaEntry)
	if entry.custom != nil {
		return entry.custom.value
	}
	return &Captcha{Code: string(entry.code[:entry.size]), ExpiresAt: entry.expires}
}

func (s *MemoryStore) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.mu.Lock()
			s.entries.expire(time.Now())
			s.mu.Unlock()
		}
	}
}

func (s *MemoryStore) Close() error {
	s.stopOnce.Do(func() { close(s.stopCh) })
	return nil
}

type Config struct {
	SharedImages *SharedImages
	Length       int
	ExpireTime   time.Duration
	Width        int
	Height       int
}

type CaptchaService struct {
	config *Config
	store  Store
}

var (
	captchaService *CaptchaService
	mu             sync.Mutex
)

func Init(cfg *Config) {
	mu.Lock()
	defer mu.Unlock()

	if captchaService != nil {
		return
	}

	if cfg == nil {
		cfg = &Config{}
	}
	if cfg.Length <= 0 {
		cfg.Length = 6
	}
	if cfg.ExpireTime <= 0 {
		cfg.ExpireTime = 1 * time.Minute
	}
	if cfg.Width <= 0 {
		cfg.Width = 120
	}
	if cfg.Height <= 0 {
		cfg.Height = 40
	}
	captchaService = &CaptchaService{
		config: cfg,
		store:  NewMemoryStore(),
	}
}

func Get() *CaptchaService {
	if captchaService == nil {
		Init(nil)
	}
	return captchaService
}

func (s *CaptchaService) ExpireSeconds() int64 {
	if s.config.ExpireTime <= 0 {
		return 0
	}
	return int64(s.config.ExpireTime / time.Second)
}

func (s *CaptchaService) GenerateByType(captchaType CaptchaType) (id, display, answer string) {
	switch captchaType {
	case TypeAlphanumeric:
		id, code := s.GenerateAlphanumeric()
		return id, code, code
	case TypeMath:
		return s.GenerateMath()
	default:
		id, code := s.Generate()
		return id, code, code
	}
}

func (s *CaptchaService) save(id, code string) {
	expires := time.Now().Add(s.config.ExpireTime)
	if store, ok := s.store.(*MemoryStore); ok {
		entry := captchaEntry{expires: expires}
		if key, compact := compactKey(id); compact && len(code) <= len(entry.code) {
			entry.key = key
			entry.size = uint8(copy(entry.code[:], code))
			store.put(id, key, compact, entry)
			return
		}
	}
	s.store.Set(id, &Captcha{Code: code, ExpiresAt: expires})
}

func (s *CaptchaService) Generate() (id string, code string) {
	id = newCaptchaID()

	code = s.generateDigitCode(s.config.Length)

	s.save(id, code)

	return id, code
}

func (s *CaptchaService) GenerateWithPrefix(prefix string) (id string, code string) {
	id = prefix + "_" + newCaptchaID()

	code = s.generateDigitCode(s.config.Length)

	s.save(id, code)

	return id, code
}

func (s *CaptchaService) GenerateAlphanumeric() (id string, code string) {
	id = newCaptchaID()

	chars := "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	codeBytes := make([]byte, s.config.Length)
	for i := 0; i < s.config.Length; i++ {
		codeBytes[i] = chars[randInt(0, len(chars))]
	}
	code = string(codeBytes)

	s.save(id, code)

	return id, code
}

func (s *CaptchaService) GenerateMath() (id, expression, answer string) {
	id = newCaptchaID()

	a := randInt(1, 20)
	b := randInt(1, 20)

	ops := []string{"+", "-", "×"}
	opIdx := randInt(0, len(ops))
	op := ops[opIdx]

	var result int
	switch op {
	case "+":
		result = a + b
	case "-":
		if a < b {
			a, b = b, a
		}
		result = a - b
	case "×":
		a = randInt(1, 10)
		b = randInt(1, 10)
		result = a * b
	}

	expression = fmt.Sprintf("%d %s %d = ?", a, op, b)
	answer = fmt.Sprintf("%d", result)

	s.save(id, answer)

	return id, expression, answer
}

func (s *CaptchaService) Verify(id, code string) bool {
	entry := s.store.Take(id)
	return entry != nil && time.Now().Before(entry.ExpiresAt) && entry.Code == code
}

func Close() error {
	mu.Lock()
	defer mu.Unlock()
	if captchaService != nil {
		if ms, ok := captchaService.store.(*MemoryStore); ok {
			_ = ms.Close()
		}
	}
	captchaService = nil
	return nil
}

func (s *CaptchaService) generateDigitCode(length int) string {
	digits := "0123456789"
	code := make([]byte, length)
	for i := 0; i < length; i++ {
		code[i] = digits[randInt(0, len(digits))]
	}
	return string(code)
}

func newCaptchaID() string {
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		panic(fmt.Errorf("captcha: 生成随机 ID 失败: %w", err))
	}
	return fmt.Sprintf("%x", idBytes)
}

func randInt(min, max int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min)))
	if err != nil {
		panic(fmt.Errorf("captcha: 生成随机验证码失败: %w", err))
	}
	return int(n.Int64()) + min
}
