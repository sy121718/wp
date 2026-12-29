package routers

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"go_wp/config"
	securityhttp "go_wp/internal/module/security/inbound/http"
	"go_wp/pkg/cache"
	"go_wp/pkg/cache/riskredis"
	"go_wp/pkg/geoip"
	"go_wp/pkg/publish"
	"go_wp/pkg/risk"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
)

// installSecurityObserver 必须先于 buildPlatform 注册的静态面、探针和业务路由。
// web.Router 在注册时固定中间件链；观察器只归本次装配持有，服务就绪后一次接齐。
func (a *assembly) installSecurityObserver() error {
	snap, err := config.Current()
	if err != nil {
		return err
	}
	// 静态发布链在业务模块之前挂载，必须在这里确定站点 CSP 的挑战来源。
	a.visitorChallenge, err = visitorLoginProtection(snap.Server)
	if err != nil {
		return err
	}
	if err := a.router.SetTrustedEdges(snap.Server.CloudflarePeers, snap.Server.EdgeOnePeers); err != nil {
		return fmt.Errorf("初始化可信回源失败: %w", err)
	}
	locator, err := geoip.Open(snap.GeoIP.DatabasePath)
	if err != nil {
		return fmt.Errorf("初始化离线 GeoIP 失败: %w", err)
	}
	a.securityGeoIP = locator
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		return fmt.Errorf("初始化 WAF 检测引擎失败: %w", err)
	}
	a.securityEngine = engine
	a.securityObserver = securityhttp.NewObserver(engine, locator)
	var publicationRead func(*web.Ctx) bool
	if snap.Server.EdgeStaticOffload {
		publicationRead = isPublicationRead
	}
	observe := a.securityObserver.Middleware(publicationRead)
	a.router.Use(func(c *web.Ctx) {
		// 缺少数据库时平台仍提供存活和就绪探针。数据库已接通但安全配置装载失败时，继续拒绝所有请求。
		if !a.dbReady && c.Request().Method == http.MethodGet {
			switch c.FullPath() {
			case "/livez", "/readyz":
				c.Next()
				return
			}
		}
		observe(c)
	})
	return nil
}

func (a *assembly) installSecurityModule(w *moduleWiring) error {
	snap, err := config.Current()
	if err != nil {
		return err
	}
	srv := snap.Server
	var detector *risk.Detector
	if srv.RiskShared && srv.RiskMode != risk.Off {
		client, err := cache.GetRedis()
		if err != nil {
			return fmt.Errorf("连接共享风控存储失败: %w", err)
		}
		mac := hmac.New(sha256.New, []byte(snap.App.Secret))
		mac.Write([]byte("gowp/risk/v1"))
		detector = risk.NewSharedDetector(mac.Sum(nil), riskredis.New(client))
	}
	if srv.RiskMode != risk.Off {
		if detector == nil {
			detector = risk.NewDetector()
		}
		detector.Configure(risk.Features{
			ReputationDays: srv.RiskReputationDays,
			Reputation:     srv.RiskReputation, Windows: srv.RiskWindows,
			Correlation: srv.RiskCorrelation, Scoring: srv.RiskScoring,
		})
	}
	w.security = securityhttp.NewSecurityModule(securityhttp.SecurityDeps{
		Platform: w.platform,
		RiskMode: srv.RiskMode,
		Detector: detector,
		Engine:   a.securityEngine,
		Admins:   w.admin.Service,
		GeoIP:    a.securityGeoIP,
	})
	svc := w.security.Service
	svc.ConfigureRisk(srv.RiskScoring, srv.RiskAdaptive, srv.RiskFeedback)
	svc.ConfigureReviewRetention(srv.RiskFeedbackDays)
	svc.ConfigureVisitorChallenge(srv.RiskSiteLogin, srv.RiskRegister)
	if err := svc.Initialize(a.bgCtx); err != nil {
		return fmt.Errorf("装载 WAF 安全配置失败: %w", err)
	}
	if srv.SecuritySpoolDir != "" {
		if err := checkSpoolPath(srv.SecuritySpoolDir, upload.LocalDir(), publish.DefaultArtifactRoot(), "public"); err != nil {
			return err
		}
		if err := svc.OpenSpool(srv.SecuritySpoolDir, srv.SecuritySpoolMB); err != nil {
			return err
		}
	}
	a.securityService = svc
	if err := a.securityObserver.Link(svc); err != nil {
		return err
	}
	return nil
}

// 与 setupStaticFace 的显式站点路由、根域 NoRoute 对齐。动态端点不能按文件后缀豁免。
func isPublicationRead(c *web.Ctx) bool {
	req := c.Request()
	if (req.Method != http.MethodGet && req.Method != http.MethodHead) || req.ContentLength != 0 || len(req.TransferEncoding) != 0 ||
		req.URL.RawQuery != "" || req.URL.ForceQuery || req.Header.Get("Upgrade") != "" || req.Header.Get("Authorization") != "" {
		return false
	}
	switch c.FullPath() {
	case siteFacePath + "/{path...}":
		return true
	case "":
		return c.Header().Get("Allow") == "" && !isControlPlanePath(req.URL.Path)
	}
	return false
}

// 目录可能在首次启动时尚未创建。解析已有父目录的符号链接后再核对发布边界。
func checkSpoolPath(dir string, roots ...string) error {
	resolve := func(path string) (string, error) {
		p, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		var suffix string
		for {
			_, err := os.Lstat(p)
			if err == nil {
				resolved, err := filepath.EvalSymlinks(p)
				return filepath.Join(resolved, suffix), err
			}
			if !errors.Is(err, os.ErrNotExist) || filepath.Dir(p) == p {
				return "", err
			}
			suffix = filepath.Join(filepath.Base(p), suffix)
			p = filepath.Dir(p)
		}
	}
	inside := func(parent, path string) bool {
		rel, err := filepath.Rel(parent, path)
		return err == nil && (rel == "." || filepath.IsLocal(rel))
	}
	target, err := resolve(dir)
	if err != nil {
		return err
	}
	for _, root := range roots {
		base, err := resolve(root)
		if err != nil {
			return err
		}
		if inside(base, target) || inside(target, base) {
			return errors.New("安全持久队列必须与发布产物、上传和公共资源目录隔离")
		}
	}
	return nil
}
