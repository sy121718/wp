package captcha

import (
	"crypto/rand"
	"fmt"
	"math/big"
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
	captchas   map[string]*Captcha
	maxEntries int
	stopCh     chan struct{}
	stopOnce   sync.Once
}

const defaultMaxEntries = 10000

func NewMemoryStore() *MemoryStore {
	store := &MemoryStore{
		captchas:   make(map[string]*Captcha),
		maxEntries: defaultMaxEntries,
		stopCh:     make(chan struct{}),
	}
	go store.cleanup()
	return store
}

func (s *MemoryStore) Set(id string, captcha *Captcha) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.captchas[id]; !exists && len(s.captchas) >= s.maxEntries {
		now := time.Now()
		for k, v := range s.captchas {
			if v.ExpiresAt.Before(now) {
				delete(s.captchas, k)
			}
		}
		if len(s.captchas) >= s.maxEntries && s.maxEntries > 0 {
			// 清理过期条目后仍满表时淘汰最早过期的条目，避免静默丢弃新验证码导致返回无效 ID。
			var oldestKey string
			var oldestExp time.Time
			first := true
			for k, v := range s.captchas {
				if first || v.ExpiresAt.Before(oldestExp) {
					oldestKey = k
					oldestExp = v.ExpiresAt
					first = false
				}
			}
			if !first {
				delete(s.captchas, oldestKey)
			}
		}
	}
	s.captchas[id] = captcha
}

// Take 在同一临界区取走验证码，答错和过期也只允许这一次尝试。
func (s *MemoryStore) Take(id string) *Captcha {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.captchas[id]
	delete(s.captchas, id)
	return entry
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
			now := time.Now()
			for id, captcha := range s.captchas {
				if captcha.ExpiresAt.Before(now) {
					delete(s.captchas, id)
				}
			}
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

func (s *CaptchaService) Generate() (id string, code string) {
	id = newCaptchaID()

	code = s.generateDigitCode(s.config.Length)

	s.store.Set(id, &Captcha{
		Code:      code,
		ExpiresAt: time.Now().Add(s.config.ExpireTime),
	})

	return id, code
}

func (s *CaptchaService) GenerateWithPrefix(prefix string) (id string, code string) {
	id = prefix + "_" + newCaptchaID()

	code = s.generateDigitCode(s.config.Length)

	s.store.Set(id, &Captcha{
		Code:      code,
		ExpiresAt: time.Now().Add(s.config.ExpireTime),
	})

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

	s.store.Set(id, &Captcha{
		Code:      code,
		ExpiresAt: time.Now().Add(s.config.ExpireTime),
	})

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

	s.store.Set(id, &Captcha{
		Code:      answer,
		ExpiresAt: time.Now().Add(s.config.ExpireTime),
	})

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
