package main

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"go_wp/config"
	"go_wp/pkg/logger"

	"golang.org/x/net/netutil"
)

// webEntry 抽象单进程的唯一 Web 入口（原生 HTTP 或内嵌 Caddy 二选一）。
type webEntry struct {
	name     string
	addr     string
	errCh    chan error
	shutdown func(ctx context.Context) error
}

// startWebEntry 按配置启动唯一一个 Web 入口，复用同一个 http.Handler。
func startWebEntry(
	serverCfg config.ServerConfig,
	handler http.Handler,
	reqCtx context.Context,
	managedDomains []string,
) (*webEntry, error) {
	if serverCfg.Caddy.Enabled {
		logger.Scene("init").With("entry", "caddy").With("mode", serverCfg.Mode).Info("选择内嵌 Caddy Web 入口")
		return startCaddyEntry(serverCfg, handler, reqCtx, managedDomains)
	}
	logger.Scene("init").With("entry", "native").With("mode", serverCfg.Mode).Info("选择原生 HTTP Web 入口")
	return startNativeEntry(serverCfg, handler, reqCtx)
}

func startNativeEntry(
	serverCfg config.ServerConfig,
	handler http.Handler,
	reqCtx context.Context,
) (*webEntry, error) {
	addr := listenAddr(serverCfg)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("监听端口 %s 失败: %w", addr, err)
	}
	if serverCfg.MaxConnections > 0 {
		ln = netutil.LimitListener(ln, serverCfg.MaxConnections)
	}

	srv := buildHTTPServer(serverCfg, handler, reqCtx)
	errCh := serveHTTPServer(srv, ln)
	return &webEntry{
		name:     "native",
		addr:     ln.Addr().String(),
		errCh:    errCh,
		shutdown: srv.Shutdown,
	}, nil
}
