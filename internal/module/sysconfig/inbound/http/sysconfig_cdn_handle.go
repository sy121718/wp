package sysconfighttp

import (
	"context"
	"strings"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
)

type cdnManager interface {
	EnsureCDNGroup(ctx context.Context) error
}

func defaultCDNViewMap() map[string]any {
	return map[string]any{
		"edge_max_age": "0",
		"cf_enabled":   "false",
		"cf_has_token": false,
		"cf_zone_id":   "",
		"cf_zone_map":  "",
		"cf_scheme":    "",
		"cf_debounce":  "1s",
	}
}

func (h *AdminHandle) loadCDNGroup(ctx context.Context) sysconfigdto.GroupViewResp {
	if mgr, ok := h.svc.(cdnManager); ok {
		_ = mgr.EnsureCDNGroup(ctx)
	}
	g, err := h.svc.GetGroup(ctx, sysconfigcontract.GroupCDN)
	if err != nil || g == nil {
		return sysconfigdto.GroupViewResp{Key: sysconfigcontract.GroupCDN, Version: 0, Data: defaultCDNViewMap()}
	}
	data := defaultCDNViewMap()
	for k, v := range g.Data {
		if k == "cf_api_token_enc" {
			s, _ := v.(string)
			data["cf_has_token"] = strings.TrimSpace(s) != ""
			continue
		}
		if v != nil {
			data[k] = v
		}
	}
	return sysconfigdto.GroupViewResp{Key: g.Key, Version: g.Version, Data: data}
}
