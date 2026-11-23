package seoservice

import (
	"context"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
)

// Bindings 返回工程已保存的 GSC/GA4 属性绑定。
func (s *Service) Bindings(ctx context.Context, projectID string) ([]seodto.TrafficBindingRow, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	rows, err := s.m.GetBindings(ctx, projectID)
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

// TrafficBindings 汇总工程绑定与 Google 可选属性，供站点设置片段直接渲染。
func (s *Service) TrafficBindings(ctx context.Context, projectID string) (*seodto.TrafficBindingsFacts, error) {
	rows, err := s.Bindings(ctx, projectID)
	if err != nil {
		return nil, err
	}
	props, err := s.GoogleProperties(ctx)
	if err != nil {
		return nil, err
	}
	facts := &seodto.TrafficBindingsFacts{
		ProjectID:       strings.TrimSpace(projectID),
		GSCOptions:      props.GSC,
		GA4Options:      props.GA4,
		GoogleConnected: props.Connected,
	}
	for _, row := range rows {
		switch row.Provider {
		case seoenums.ProviderGSC:
			facts.GSCProperty = row.Property
		case seoenums.ProviderGA4:
			facts.GA4Property = row.Property
		}
	}
	return facts, nil
}

// SaveBindings 在同一个工程事务里保存 GSC/GA4 属性；空值表示未绑定。
func (s *Service) SaveBindings(ctx context.Context, projectID, gscProperty, ga4Property string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	return s.m.SaveBindings(ctx, projectID, map[string]string{
		seoenums.ProviderGSC: strings.TrimSpace(gscProperty),
		seoenums.ProviderGA4: strings.TrimSpace(ga4Property),
	})
}
