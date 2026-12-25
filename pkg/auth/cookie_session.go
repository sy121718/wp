package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	json "go_wp/pkg/jsonx"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"go_wp/pkg/cache"
	"go_wp/pkg/logger"
	"go_wp/pkg/web/sitehttps"

	gsessions "github.com/gorilla/sessions"
	"go_wp/pkg/web"
)

// Config 声明会话与认证组件启动配置。
type Config struct {
	SessionSecret string `yaml:"session_secret"`
	ServerMode    string `yaml:"-"`
	RedisEnabled  bool   `yaml:"-"`
}

const (
	sessionName = "gowp_session"

	sessionUserKey = "auth_user"

	defaultSessionSecret = "gosky-dev-session-secret-change-me-in-production"

	defaultSessionMaxAge    = 24 * 60 * 60
	rememberMeSessionMaxAge = 30 * 24 * 60 * 60
)

type sessionRuntime struct {
	store  gsessions.Store
	secret string
	secure bool
}

var (
	sessionMu  sync.Mutex
	sessionRef atomic.Pointer[sessionRuntime]
)

type CookieSession struct {
	SessionID string `json:"session_id"`
	UserID    uint64 `json:"user_id,omitempty"`
}

var weakSessionSecrets = map[string]struct{}{
	defaultSessionSecret:                  {},
	"your-session-secret-key-change-this": {},
	"your-secret-key":                     {},
}

const minSessionSecretLen = 32

func maxSessionCookieAge() int {
	if rememberMeSessionMaxAge > defaultSessionMaxAge {
		return rememberMeSessionMaxAge
	}
	return defaultSessionMaxAge
}

func applyCodecMaxAge(store gsessions.Store) {
	if gs, ok := store.(interface{ MaxAge(int) }); ok {
		gs.MaxAge(maxSessionCookieAge())
	}
}

func weakSessionSecret(secret string, release bool) bool {
	if secret == "" {
		return true
	}
	if release && len(secret) < minSessionSecretLen {
		return true
	}
	_, ok := weakSessionSecrets[secret]
	return ok
}

func Init(cfg Config) error {
	if sessionRef.Load() != nil {
		return nil
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()

	if sessionRef.Load() != nil {
		return nil
	}

	configured := strings.TrimSpace(cfg.SessionSecret)
	release := strings.EqualFold(strings.TrimSpace(cfg.ServerMode), "release")

	secret := configured
	if secret == "" {
		secret = defaultSessionSecret
	}

	if weakSessionSecret(secret, release) {
		if release {
			return errors.New("生产环境（server.mode=release）auth.session_secret 未配置、过短（<32 字符）或使用了弱默认值，拒绝启动：请配置高强度随机密钥")
		}
		if configured == "" {
			logger.Scene("init").Warn("auth.session_secret 未配置，使用开发默认值，生产环境必须修改")
		} else {
			logger.Scene("init").Warn("auth.session_secret 为已知弱值，生产环境必须更换")
		}
	}

	if cfg.RedisEnabled && !cache.IsInited() {
		return errors.New("认证会话存储不可用：cache（Redis）组件未就绪，请检查 redis 配置与组件初始化顺序")
	}

	secure := sitehttps.Enabled()
	store := gsessions.NewCookieStore([]byte(secret))
	store.Options = &gsessions.Options{
		Path:     "/",
		MaxAge:   defaultSessionMaxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
	applyCodecMaxAge(store)

	sessionRef.Store(&sessionRuntime{
		store:  store,
		secret: secret,
		secure: secure,
	})
	logger.Scene("init").Info("会话存储（Session + Cookie）初始化成功")
	return nil
}

func SessionSecret() string {
	rt := sessionRef.Load()
	if rt == nil {
		return ""
	}
	return rt.secret
}

func NamedCookieStore(name string) (gsessions.Store, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("cookie 名不能为空")
	}

	rt := sessionRef.Load()
	if rt == nil || rt.secret == "" {
		return nil, errors.New("会话存储未初始化（请先调用 auth.Init）")
	}

	if name == sessionName && rt.store != nil {
		return rt.store, nil
	}

	store := gsessions.NewCookieStore([]byte(rt.secret))
	store.Options = &gsessions.Options{
		Path:     "/",
		MaxAge:   defaultSessionMaxAge,
		HttpOnly: true,
		Secure:   rt.secure,
		SameSite: http.SameSiteLaxMode,
	}
	applyCodecMaxAge(store)
	return store, nil
}

func Ready() error {
	rt := sessionRef.Load()
	if rt == nil || rt.store == nil {
		return errors.New("会话存储未初始化")
	}
	return nil
}

func Close() error {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	sessionRef.Store(nil)
	return nil
}

func NewSessionID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func sessionStart(c *web.Ctx) (*gsessions.Session, error) {
	rt := sessionRef.Load()
	if rt == nil || rt.store == nil {
		return nil, errors.New("会话存储未初始化")
	}
	return rt.store.Get(c.Request(), sessionName)
}

func SaveCookieSession(c *web.Ctx, cs *CookieSession, rememberMe bool) error {
	if cs == nil {
		return errors.New("会话信息不能为空")
	}
	session, err := sessionStart(c)
	// gorilla/sessions 遇到旧密钥或坏 cookie 时会返回 (newEmptySession, decodeErr)；
	// 只要拿到了新 session，覆盖写入即可自愈，不能把用户永久锁死。
	if session == nil {
		return err
	}

	payload, err := json.Marshal(cs)
	if err != nil {
		return err
	}
	session.Values[sessionUserKey] = string(payload)

	if rememberMe {
		session.Options.MaxAge = rememberMeSessionMaxAge
	} else {
		session.Options.MaxAge = defaultSessionMaxAge
	}
	return session.Save(c.Request(), c.Writer())
}

func GetCookieSession(c *web.Ctx) (*CookieSession, error) {
	session, err := sessionStart(c)
	if err != nil || session == nil {
		return nil, nil
	}

	raw, ok := session.Values[sessionUserKey].(string)
	if !ok || raw == "" {
		return nil, nil
	}

	var cs CookieSession
	if err := json.Unmarshal([]byte(raw), &cs); err != nil {
		return nil, nil
	}
	return &cs, nil
}

func ClearSession(c *web.Ctx) error {
	session, err := sessionStart(c)
	if session == nil {
		return err
	}
	session.Values = make(map[interface{}]interface{})
	session.Options.MaxAge = -1
	session.Options.Path = "/"
	return session.Save(c.Request(), c.Writer())
}

func GetSessionValue(c *web.Ctx, key string) (interface{}, bool) {
	session, err := sessionStart(c)
	if err != nil || session == nil {
		return nil, false
	}
	v, ok := session.Values[key]
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

func SetSessionValue(c *web.Ctx, key string, value interface{}) error {
	session, err := sessionStart(c)
	if session == nil {
		return err
	}
	session.Values[key] = value
	return session.Save(c.Request(), c.Writer())
}
