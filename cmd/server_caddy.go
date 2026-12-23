//go:build !nocaddy

package main

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"go_wp/config"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	_ "github.com/caddyserver/caddy/v2/modules/caddytls"
	_ "github.com/caddyserver/caddy/v2/modules/filestorage"
)

var (
	caddyRegisterOnce     sync.Once
	caddyConfigMu         sync.Mutex
	caddyRunning          bool
	caddyActiveInstanceID uint64
	caddyGenSeq           atomic.Uint64

	caddyRegistryMu sync.RWMutex
	caddyRegistry   = make(map[uint64]*caddyHandlerSlot)
)

type caddyHandlerSlot struct {
	instanceID uint64
	handler    atomic.Pointer[http.Handler]
}

func (s *caddyHandlerSlot) clear() {
	if s == nil {
		return
	}
	s.handler.Store(nil)
}

func registerCaddyHandler(handler http.Handler) *caddyHandlerSlot {
	id := caddyGenSeq.Add(1)
	slot := &caddyHandlerSlot{instanceID: id}
	slot.handler.Store(&handler)

	caddyRegistryMu.Lock()
	caddyRegistry[id] = slot
	caddyRegistryMu.Unlock()
	return slot
}

func lookupCaddyHandler(id uint64) (*caddyHandlerSlot, bool) {
	if id == 0 {
		return nil, false
	}
	caddyRegistryMu.RLock()
	slot, ok := caddyRegistry[id]
	caddyRegistryMu.RUnlock()
	if !ok || slot == nil || slot.handler.Load() == nil {
		return nil, false
	}
	return slot, true
}

func unregisterCaddyHandler(id uint64, slot *caddyHandlerSlot) {
	slot.clear()
	if id == 0 {
		return
	}
	caddyRegistryMu.Lock()
	if current, ok := caddyRegistry[id]; ok && (slot == nil || current == slot) {
		delete(caddyRegistry, id)
	}
	caddyRegistryMu.Unlock()
}

// gowpCaddyHandler 是 Caddy HTTP 链上的终端 Handler，只做进程内转发到当前实例绑定的 Router。
// Caddy v2 的模块注册表与 caddy.Run/Stop 为进程级全局，这里按 instance_id 将 Handler 与单次运行实例隔离，
// 避免多实例/重复测试共享单个全局可变指针，并在重载或停止时通过 Cleanup 立即释放旧实例引用。
type gowpCaddyHandler struct {
	InstanceID uint64 `json:"instance_id"`
	slot       atomic.Pointer[caddyHandlerSlot]
}

func (*gowpCaddyHandler) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.gowp",
		New: func() caddy.Module { return new(gowpCaddyHandler) },
	}
}

func (h *gowpCaddyHandler) Provision(caddy.Context) error {
	slot, ok := lookupCaddyHandler(h.InstanceID)
	if !ok {
		return fmt.Errorf("未找到 Caddy 实例 %d 对应的应用 Handler（可能已关闭或未注册）", h.InstanceID)
	}
	h.slot.Store(slot)
	return nil
}

func (h *gowpCaddyHandler) Cleanup() error {
	h.slot.Store(nil)
	return nil
}

func (h *gowpCaddyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request, _ caddyhttp.Handler) error {
	slot := h.slot.Load()
	if slot == nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return nil
	}
	hp := slot.handler.Load()
	if hp == nil || *hp == nil {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return nil
	}
	(*hp).ServeHTTP(w, r)
	return nil
}

var (
	_ caddy.Provisioner           = (*gowpCaddyHandler)(nil)
	_ caddy.CleanerUpper          = (*gowpCaddyHandler)(nil)
	_ caddyhttp.MiddlewareHandler = (*gowpCaddyHandler)(nil)
)

func ensureCaddyModuleRegistered() {
	caddyRegisterOnce.Do(func() {
		caddy.RegisterModule(new(gowpCaddyHandler))
	})
}

func buildCaddyConfig(serverCfg config.ServerConfig, managedDomains []string, instanceID uint64) (*caddy.Config, string, error) {
	if instanceID == 0 {
		return nil, "", fmt.Errorf("Caddy 实例 ID 无效: 0")
	}
	devMode := mw.DevMode() || !strings.EqualFold(strings.TrimSpace(serverCfg.Mode), "release")
	dataDir := strings.TrimSpace(serverCfg.Caddy.DataDir)
	if dataDir == "" {
		dataDir = "data/caddy"
	}
	if !devMode {
		absDir, err := filepath.Abs(dataDir)
		if err != nil {
			return nil, "", fmt.Errorf("解析 Caddy 证书存储目录失败: %w", err)
		}
		if err := ensureWritableDir(absDir); err != nil {
			return nil, "", fmt.Errorf("Caddy 证书存储目录不可写（%s）: %w", absDir, err)
		}
		dataDir = absDir
	}

	terminalHandlerRaw, err := json.Marshal(struct {
		Handler    string `json:"handler"`
		InstanceID uint64 `json:"instance_id"`
	}{
		Handler:    "gowp",
		InstanceID: instanceID,
	})
	if err != nil {
		return nil, "", fmt.Errorf("序列化 Caddy 终端 Handler 配置失败: %w", err)
	}

	var listenAddrs []string
	var primaryAddr string
	routes := caddyhttp.RouteList{
		{
			HandlersRaw: []json.RawMessage{terminalHandlerRaw},
		},
	}

	srv := &caddyhttp.Server{
		ReadHeaderTimeout: caddy.Duration(serverCfg.ReadHeaderTimeout),
		IdleTimeout:       caddy.Duration(serverCfg.IdleTimeout),
		Routes:            routes,
	}

	httpApp := &caddyhttp.App{
		Servers: map[string]*caddyhttp.Server{
			"gowp": srv,
		},
	}

	if devMode {
		primaryAddr = listenAddr(serverCfg)
		listenAddrs = []string{primaryAddr}
		srv.Listen = listenAddrs
		srv.AutoHTTPS = &caddyhttp.AutoHTTPSConfig{
			Disabled: true,
		}
	} else {
		httpApp.HTTPPort = serverCfg.Caddy.HTTPPort
		httpApp.HTTPSPort = serverCfg.Caddy.HTTPSPort
		primaryAddr = fmt.Sprintf(":%d / :%d", serverCfg.Caddy.HTTPPort, serverCfg.Caddy.HTTPSPort)
		srv.Listen = []string{fmt.Sprintf(":%d", serverCfg.Caddy.HTTPSPort)}

		// 仅将明确传入的已验证域名交给自动 HTTPS，拒绝未知 Host 触发签发。
		cleanedDomains := make([]string, 0, len(managedDomains))
		seen := make(map[string]struct{}, len(managedDomains))
		for _, d := range managedDomains {
			d = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(d, ".")))
			if d == "" {
				continue
			}
			if _, ok := seen[d]; ok {
				continue
			}
			seen[d] = struct{}{}
			cleanedDomains = append(cleanedDomains, d)
		}
		if len(cleanedDomains) > 0 {
			hostMatcherRaw, merr := json.Marshal(caddyhttp.MatchHost(cleanedDomains))
			if merr != nil {
				return nil, "", fmt.Errorf("序列化 Caddy Host 匹配器失败: %w", merr)
			}
			srv.Routes = caddyhttp.RouteList{
				{
					MatcherSetsRaw: caddyhttp.RawMatcherSets{
						{
							"host": hostMatcherRaw,
						},
					},
					HandlersRaw: []json.RawMessage{terminalHandlerRaw},
				},
				{
					HandlersRaw: []json.RawMessage{terminalHandlerRaw},
				},
			}
		} else {
			srv.AutoHTTPS = &caddyhttp.AutoHTTPSConfig{
				Disabled: true,
			}
		}
	}

	httpAppRaw, err := json.Marshal(httpApp)
	if err != nil {
		return nil, "", fmt.Errorf("序列化 Caddy HTTP App 配置失败: %w", err)
	}

	storageRaw, err := json.Marshal(map[string]string{
		"module": "file_system",
		"root":   dataDir,
	})
	if err != nil {
		return nil, "", fmt.Errorf("序列化 Caddy 存储配置失败: %w", err)
	}

	persistAutosave := false
	apps := caddy.ModuleMap{
		"http": httpAppRaw,
	}
	if !devMode {
		if email := strings.TrimSpace(serverCfg.Caddy.Email); email != "" {
			tlsRaw, terr := json.Marshal(map[string]any{
				"automation": map[string]any{
					"policies": []map[string]any{
						{
							"issuers": []map[string]any{
								{
									"module": "acme",
									"email":  email,
								},
							},
						},
					},
				},
			})
			if terr != nil {
				return nil, "", fmt.Errorf("序列化 Caddy TLS App 配置失败: %w", terr)
			}
			apps["tls"] = tlsRaw
		}
	}
	cfg := &caddy.Config{
		Admin: &caddy.AdminConfig{
			Disabled: true,
			Config:   &caddy.ConfigSettings{Persist: &persistAutosave},
		},
		StorageRaw: storageRaw,
		AppsRaw:    apps,
	}
	return cfg, primaryAddr, nil
}

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".write-probe-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

func startCaddyEntry(
	serverCfg config.ServerConfig,
	handler http.Handler,
	_ context.Context,
	managedDomains []string,
) (*webEntry, error) {
	ensureCaddyModuleRegistered()

	caddyConfigMu.Lock()
	defer caddyConfigMu.Unlock()

	slot := registerCaddyHandler(handler)

	cfg, addr, err := buildCaddyConfig(serverCfg, managedDomains, slot.instanceID)
	if err != nil {
		unregisterCaddyHandler(slot.instanceID, slot)
		return nil, err
	}

	if err := caddy.Run(cfg); err != nil {
		unregisterCaddyHandler(slot.instanceID, slot)
		return nil, fmt.Errorf("启动内嵌 Caddy 失败: %w", err)
	}
	caddyRunning = true
	caddyActiveInstanceID = slot.instanceID
	logger.Scene("init").With("addr", addr).With("instance_id", slot.instanceID).With("domains", len(managedDomains)).Info("内嵌 Caddy 已启动")

	errCh := make(chan error)
	var stopOnce sync.Once
	return &webEntry{
		name:  "caddy",
		addr:  addr,
		errCh: errCh,
		shutdown: func(context.Context) error {
			var stopErr error
			stopOnce.Do(func() {
				caddyConfigMu.Lock()
				defer caddyConfigMu.Unlock()
				defer close(errCh)
				if caddyRunning && caddyActiveInstanceID == slot.instanceID {
					stopErr = caddy.Stop()
					caddyRunning = false
					caddyActiveInstanceID = 0
				}
				unregisterCaddyHandler(slot.instanceID, slot)
			})
			return stopErr
		},
	}, nil
}

// reloadCaddyDomains 在域名代次变更后串行热更新内嵌 Caddy（无管理端口，进程内加载）。
func reloadCaddyDomains(serverCfg config.ServerConfig, managedDomains []string) error {
	caddyConfigMu.Lock()
	defer caddyConfigMu.Unlock()
	if !caddyRunning || caddyActiveInstanceID == 0 {
		return nil
	}
	cfg, _, err := buildCaddyConfig(serverCfg, managedDomains, caddyActiveInstanceID)
	if err != nil {
		return err
	}
	return caddy.Run(cfg)
}
