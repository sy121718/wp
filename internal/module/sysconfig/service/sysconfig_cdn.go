package sysconfigservice

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigmodel "go_wp/internal/module/sysconfig/model"
	"go_wp/pkg/crypto"
	"go_wp/pkg/publish"
)

const (
	MaxCDNEdgeMaxAgeSec = 31536000
	defaultCDNDebounce  = time.Second
)

// DefaultCDN 返回边缘缓存与 Cloudflare 刷新的默认兜底值（安全关闭）。
func DefaultCDN() sysconfigdto.CDNSettings {
	return sysconfigdto.CDNSettings{
		EdgeMaxAge:     0,
		CFEnabled:      false,
		CFZoneMap:      map[string]string{},
		CFDebounce:     defaultCDNDebounce,
		CFDebounceText: "1s",
	}
}

// ParseCDNZoneMap 解析多行「域名=ZoneID」文本（忽略空行与 # 注释），返回规范化 map 与标准化文本。
func ParseCDNZoneMap(raw string) (map[string]string, string, error) {
	out := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		parts := strings.SplitN(s, "=", 2)
		if len(parts) != 2 {
			return nil, "", fmt.Errorf("zone_map 格式需为「域名=ZoneID」: %q", s)
		}
		host := strings.ToLower(strings.TrimSpace(parts[0]))
		zid := strings.TrimSpace(parts[1])
		if host == "" || zid == "" || strings.ContainsAny(host, " /\t") || strings.ContainsAny(zid, " /\t") {
			return nil, "", fmt.Errorf("zone_map 项不合法: %q", s)
		}
		out[host] = zid
	}
	if len(out) == 0 {
		return out, "", nil
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, k+"="+out[k])
	}
	return out, strings.Join(lines, "\n"), nil
}

// EncryptCDNToken 使用服务密钥 AES-GCM 加密 Cloudflare API Token。
func (s *Service) EncryptCDNToken(plain string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	if s == nil || s.secret == "" {
		return "", crypto.ErrCipherKeyMissing
	}
	return crypto.Encrypt(plain, s.secret)
}

func (s *Service) decryptCDNToken(enc string) string {
	enc = strings.TrimSpace(enc)
	if enc == "" || s == nil || s.secret == "" {
		return ""
	}
	plain, err := crypto.Decrypt(enc, s.secret)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(plain)
}

// InvalidateCDN 清空进程内 CDN 配置缓存，下次读取会从数据库刷新。
func (s *Service) InvalidateCDN() {
	if s == nil {
		return
	}
	s.cdnCache.invalidate()
}

func cloneCDNSettings(in sysconfigdto.CDNSettings) sysconfigdto.CDNSettings {
	out := in
	if in.CFZoneMap != nil {
		out.CFZoneMap = maps.Clone(in.CFZoneMap)
	}
	return out
}

// EnsureCDNGroup 在数据库缺少 cdn 分组时幂等补齐默认分组记录。
func (s *Service) EnsureCDNGroup(ctx context.Context) error {
	if s == nil || s.m == nil {
		return nil
	}
	return s.m.EnsureGroup(ctx, sysconfigcontract.GroupCDN, "边缘缓存与 CDN",
		"公开静态 HTML 页面的边缘缓存时长（s-maxage）与 Cloudflare 发布后自动刷新配置。", sysconfigmodel.JSONMap{
			sysconfigcontract.KeyCDNEdgeMaxAge:    "0",
			sysconfigcontract.KeyCDNCFEnabled:     "false",
			sysconfigcontract.KeyCDNCFAPITokenEnc: "",
			sysconfigcontract.KeyCDNCFZoneID:      "",
			sysconfigcontract.KeyCDNCFZoneMap:     "",
			sysconfigcontract.KeyCDNCFScheme:      "",
			sysconfigcontract.KeyCDNCFDebounce:    "1s",
		})
}

// GetCDN 读取数据库中的 CDN 配置（带 TTL 与代际控制缓存；未配置时返回安全关闭默认值）。
func (s *Service) GetCDN(ctx context.Context) sysconfigdto.CDNSettings {
	if s == nil || s.m == nil {
		return DefaultCDN()
	}
	now := time.Now()
	cached, startGen, hit := s.cdnCache.load(now)
	if hit {
		return cloneCDNSettings(cached)
	}
	e, err := s.m.FindByKey(ctx, sysconfigcontract.GroupCDN)
	if err != nil || e == nil {
		return DefaultCDN()
	}
	norm := s.normalizeCDN(e.ConfigData, e.Version > 1)
	s.cdnCache.storeIfGen(startGen, cloneCDNSettings(norm), configCacheTTL, time.Now())
	return cloneCDNSettings(norm)
}

func (s *Service) normalizeCDN(data map[string]any, versionBumped bool) sysconfigdto.CDNSettings {
	out := DefaultCDN()
	if rawAge := mapString(data, sysconfigcontract.KeyCDNEdgeMaxAge); rawAge != "" {
		if n, err := strconv.Atoi(rawAge); err == nil && n >= 0 && n <= MaxCDNEdgeMaxAgeSec {
			out.EdgeMaxAge = n
		}
	}
	out.CFEnabled = strings.EqualFold(mapString(data, sysconfigcontract.KeyCDNCFEnabled), "true")
	enc := mapString(data, sysconfigcontract.KeyCDNCFAPITokenEnc)
	out.CFHasToken = enc != ""
	out.CFAPIToken = s.decryptCDNToken(enc)
	out.CFZoneID = mapString(data, sysconfigcontract.KeyCDNCFZoneID)
	if zm, normText, err := ParseCDNZoneMap(mapString(data, sysconfigcontract.KeyCDNCFZoneMap)); err == nil {
		out.CFZoneMap = zm
		out.CFZoneMapText = normText
	}
	if sch := strings.ToLower(mapString(data, sysconfigcontract.KeyCDNCFScheme)); sch == "http" || sch == "https" {
		out.CFScheme = sch
	}
	if rawDeb := mapString(data, sysconfigcontract.KeyCDNCFDebounce); rawDeb != "" {
		if d, err := time.ParseDuration(rawDeb); err == nil && d > 0 {
			out.CFDebounce = d
			out.CFDebounceText = rawDeb
		}
	}
	out.Configured = versionBumped || out.EdgeMaxAge > 0 || out.CFEnabled || out.CFHasToken || out.CFZoneID != "" || len(out.CFZoneMap) > 0
	return out
}

// ResolveEffectiveCDN 合并后台系统设置与启动期 config.yaml/环境变量配置：
// 后台保存过 CDN 配置时以数据库为准（Token 留空时允许回退环境变量 Token）；否则沿用启动期配置。
func (s *Service) ResolveEffectiveCDN(ctx context.Context, fallbackEdgeMaxAge int, fallbackCF publish.CloudflareConfig) (int, publish.CloudflareConfig) {
	dbCfg := s.GetCDN(ctx)
	if !dbCfg.Configured {
		return fallbackEdgeMaxAge, fallbackCF
	}
	token := dbCfg.CFAPIToken
	if token == "" {
		token = strings.TrimSpace(fallbackCF.APIToken)
	}
	scheme := dbCfg.CFScheme
	if scheme == "" {
		scheme = fallbackCF.Scheme
	}
	cf := publish.CloudflareConfig{
		Enabled:  dbCfg.CFEnabled,
		APIToken: token,
		ZoneID:   dbCfg.CFZoneID,
		ZoneMap:  dbCfg.CFZoneMap,
		Scheme:   scheme,
		Debounce: dbCfg.CFDebounce,
		APIBase:  fallbackCF.APIBase,
	}
	return dbCfg.EdgeMaxAge, cf
}
