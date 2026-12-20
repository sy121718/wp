//go:build nocaddy

package main

import (
	"context"
	"fmt"
	"net/http"

	"go_wp/config"
)

func startCaddyEntry(
	_ config.ServerConfig,
	_ http.Handler,
	_ context.Context,
	_ []string,
) (*webEntry, error) {
	return nil, fmt.Errorf("当前为精简构建（nocaddy），不包含内嵌 Caddy 入口")
}

func reloadCaddyDomains(_ config.ServerConfig, _ []string) error {
	return nil
}
