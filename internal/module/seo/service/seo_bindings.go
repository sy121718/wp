package seoservice

import (
	"context"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
)

// resolveProjectID 解析显式工程 ID；单站未传时回落首个站点工程。
func (s *Service) resolveProjectID(ctx context.Context, projectID string) (string, error) {
	if id := strings.TrimSpace(projectID); id != "" {
		if !isValidUUID(id) {
			return "", seoenums.Err(seoenums.ErrProjectBad)
		}
		return id, nil
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return "", err
	}
	return pickProjectOption("", projects), nil
}

// Bindings 返回工程已保存的 GSC/GA4 属性绑定。
func (s *Service) Bindings(ctx context.Context, projectID string) ([]seodto.TrafficBindingRow, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	rows, err := s.m.GetBindings(ctx, resolved)
	if err != nil {
		return nil, err
	}
	out := make([]seodto.TrafficBindingRow, 0, len(rows))
	for _, row := range rows {
		lastSync := ""
		if row.LastSyncAt != nil {
			lastSync = row.LastSyncAt.Format("2006-01-02 15:04")
		}
		out = append(out, seodto.TrafficBindingRow{
			Provider: row.Provider, Property: row.Property,
			Status: row.SyncStatus, LastSyncAt: lastSync, SyncError: row.SyncError,
		})
	}
	return out, nil
}

// TrafficBindings 汇总工程绑定与可选 Google 属性列表，供站点设置与授权页直接渲染。
// withCandidates=false 时（只读角色）不拉取上游候选列表，避免无益外部调用与字段泄露。
// 上游属性列表拉取失败时保留已保存绑定并标记 PropsLoadFailed，回退手填框而不中断页面。
func (s *Service) TrafficBindings(ctx context.Context, projectID string, withCandidates bool) (*seodto.TrafficBindingsFacts, error) {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if resolved == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	rows, err := s.Bindings(ctx, resolved)
	if err != nil {
		return nil, err
	}
	facts := &seodto.TrafficBindingsFacts{ProjectID: resolved}
	if withCandidates {
		props, perr := s.GoogleProperties(ctx)
		if perr != nil {
			facts.PropsLoadFailed = true
		} else if props != nil {
			facts.GSCOptions = props.GSC
			facts.GA4Options = props.GA4
			facts.GoogleConnected = props.Connected
		}
	}
	for _, row := range rows {
		switch row.Provider {
		case seoenums.ProviderGSC:
			facts.GSCProperty = row.Property
		case seoenums.ProviderGA4:
			facts.GA4Property = row.Property
		}
	}
	facts.GSCOptions = preserveBinding(facts.GSCOptions, facts.GSCProperty)
	facts.GA4Options = preserveBinding(facts.GA4Options, facts.GA4Property)
	return facts, nil
}

// Google 列表可能只覆盖当前账号可见资源。缺少原绑定时退回可手填模式，避免保存另一项时误解绑。
func preserveBinding(options []seodto.PropertyOption, current string) []seodto.PropertyOption {
	if current == "" {
		return options
	}
	for _, option := range options {
		if option.ID == current {
			return options
		}
	}
	return nil
}

// SaveBindings 在同一个工程事务里保存 GSC/GA4 属性；空值表示未绑定。
func (s *Service) SaveBindings(ctx context.Context, projectID, gscProperty, ga4Property string) error {
	resolved, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if resolved == "" {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	return s.m.SaveBindings(ctx, resolved, map[string]string{
		seoenums.ProviderGSC: strings.TrimSpace(gscProperty),
		seoenums.ProviderGA4: strings.TrimSpace(ga4Property),
	})
}
