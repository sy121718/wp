package sysconfighttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/facing"
)

const groupCDN = "cdn"

var cdnEditableKeys = []string{
	"edge_max_age", "cf_enabled", "cf_api_token_enc",
	"cf_zone_id", "cf_zone_map", "cf_scheme", "cf_debounce",
}

type cdnManager interface {
	EnsureCDNGroup(ctx context.Context) error
	EncryptCDNToken(plain string) (string, error)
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
	g, err := h.svc.GetGroup(ctx, groupCDN)
	if err != nil || g == nil {
		return sysconfigdto.GroupViewResp{Key: groupCDN, Version: 0, Data: defaultCDNViewMap()}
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

func hasCDNInput(req *sysconfigdto.SystemSaveReq) bool {
	if req == nil {
		return false
	}
	return req.CDNVersion > 0 ||
		strings.TrimSpace(req.CDNEdgeMaxAge) != "" ||
		strings.TrimSpace(req.CDNCFEnabled) != "" ||
		strings.TrimSpace(req.CDNCFAPIToken) != "" ||
		strings.TrimSpace(req.CDNCFClearToken) != "" ||
		strings.TrimSpace(req.CDNCFZoneID) != "" ||
		strings.TrimSpace(req.CDNCFZoneMap) != "" ||
		strings.TrimSpace(req.CDNCFScheme) != "" ||
		strings.TrimSpace(req.CDNCFDebounce) != ""
}

func (h *AdminHandle) attachCDNSaveInput(ctx context.Context, req *sysconfigdto.SystemSaveReq, saveInputs map[string]saveGroupInput) (int, error) {
	if !hasCDNInput(req) {
		return 0, nil
	}
	ver := req.CDNVersion
	if mgr, ok := h.svc.(cdnManager); ok && ver <= 0 {
		if err := mgr.EnsureCDNGroup(ctx); err != nil {
			return http.StatusInternalServerError, err
		}
	}
	cur, err := h.svc.GetGroup(ctx, groupCDN)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if ver <= 0 {
		ver = cur.Version
	}
	vals, status, verr := h.buildCDNValues(req, cur.Data)
	if verr != nil {
		return status, verr
	}
	saveInputs[groupCDN] = saveGroupInput{version: ver, values: vals}
	return 0, nil
}

func (h *AdminHandle) buildCDNValues(req *sysconfigdto.SystemSaveReq, current map[string]any) (map[string]string, int, error) {
	edgeAge := 0
	if raw := strings.TrimSpace(req.CDNEdgeMaxAge); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > sysconfigservice.MaxCDNEdgeMaxAgeSec {
			return nil, http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
		}
		edgeAge = n
	}
	scheme := strings.ToLower(strings.TrimSpace(req.CDNCFScheme))
	if scheme != "" && scheme != "http" && scheme != "https" {
		return nil, http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	deb := strings.TrimSpace(req.CDNCFDebounce)
	if deb == "" {
		deb = "1s"
	}
	if d, err := time.ParseDuration(deb); err != nil || d <= 0 {
		return nil, http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	zm, normMap, zerr := sysconfigservice.ParseCDNZoneMap(req.CDNCFZoneMap)
	if zerr != nil {
		return nil, http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	enabled := isFormChecked(req.CDNCFEnabled)
	zoneID := strings.TrimSpace(req.CDNCFZoneID)
	tokEnc, status, terr := h.resolveCDNTokenEnc(req, current)
	if terr != nil {
		return nil, status, terr
	}
	if enabled && zoneID == "" && len(zm) == 0 {
		return nil, http.StatusBadRequest, facing.WithStatus(facing.New(sysconfigenums.ErrInvalidParam), http.StatusBadRequest)
	}
	return map[string]string{
		"edge_max_age":     strconv.Itoa(edgeAge),
		"cf_enabled":       strconv.FormatBool(enabled),
		"cf_api_token_enc": tokEnc,
		"cf_zone_id":       zoneID,
		"cf_zone_map":      normMap,
		"cf_scheme":        scheme,
		"cf_debounce":      deb,
	}, 0, nil
}

func (h *AdminHandle) resolveCDNTokenEnc(req *sysconfigdto.SystemSaveReq, current map[string]any) (string, int, error) {
	if isFormChecked(req.CDNCFClearToken) {
		return "", 0, nil
	}
	if plain := strings.TrimSpace(req.CDNCFAPIToken); plain != "" {
		mgr, ok := h.svc.(cdnManager)
		if !ok {
			return "", http.StatusInternalServerError, facing.New(sysconfigenums.ErrInvalidParam)
		}
		enc, err := mgr.EncryptCDNToken(plain)
		if err != nil {
			return "", http.StatusInternalServerError, err
		}
		return enc, 0, nil
	}
	prev, _ := current["cf_api_token_enc"].(string)
	return strings.TrimSpace(prev), 0, nil
}

func isFormChecked(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}
