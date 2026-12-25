package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	"go_wp/pkg/database"

	"gorm.io/gorm"
)

// registerAdminDomain 本地运维命令：在无访客站点/无域名冷启动场景下登记独立管理域名到 domain_claims。
// 不启动 HTTP 监听，不启动证书签发器；由运行中的服务协调者完成核验与签发。
func registerAdminDomain(rawDomain string) error {
	domain, err := projectdto.NormalizeDomain(rawDomain)
	if err != nil {
		return fmt.Errorf("管理域名非法: %w", err)
	}
	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("数据库未就绪: %w", err)
	}
	ctx := context.Background()
	now := time.Now().UTC()
	var tokenBytes [16]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return fmt.Errorf("生成管理域名验证令牌失败: %w", err)
	}
	token := "gowp-admin-verify=" + hex.EncodeToString(tokenBytes[:])

	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing projectmodel.DomainClaimEntity
		ferr := tx.Where("domain = ?", domain).First(&existing).Error
		if ferr == nil {
			if existing.Purpose != projectdto.DomainPurposeAdmin {
				return fmt.Errorf("域名 %s 已被访客站点占用，无法用作管理域名", domain)
			}
			fmt.Printf("管理域名已登记: %s\n验证状态: %s\n证书状态: %s\n应用状态: %s\nTXT 验证值: %s\n",
				existing.Domain, existing.VerifyStatus, existing.CertStatus, existing.ApplyState, existing.VerifyToken)
			return nil
		}
		if !errors.Is(ferr, gorm.ErrRecordNotFound) {
			return ferr
		}
		claim := &projectmodel.DomainClaimEntity{
			Domain:          domain,
			Purpose:         projectdto.DomainPurposeAdmin,
			ProjectID:       nil,
			ClaimRevision:   1,
			VerifyStatus:    projectdto.DomainVerifyPending,
			VerifyToken:     token,
			CertStatus:      projectdto.CertStatusUnmanaged,
			ApplyState:      projectdto.DomainApplyPending,
			AppliedRevision: 0,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if cerr := tx.Create(claim).Error; cerr != nil {
			return cerr
		}
		fmt.Printf("已登记管理域名: %s\nTXT 记录名称: _gowp-challenge.%s\nTXT 验证值: %s\n", domain, domain, token)
		return nil
	})
	return err
}

func showAdminDomainStatus() error {
	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("数据库未就绪: %w", err)
	}
	var claims []projectmodel.DomainClaimEntity
	if err := db.Where("purpose = ?", projectdto.DomainPurposeAdmin).Order("create_time ASC").Find(&claims).Error; err != nil {
		return err
	}
	if len(claims) == 0 {
		fmt.Println("当前未登记任何管理域名")
		return nil
	}
	for _, c := range claims {
		fmt.Printf("域名: %s | 代次: %d | 验证: %s | 证书: %s | 应用: %s | 错误: %s\n",
			c.Domain, c.ClaimRevision, c.VerifyStatus, c.CertStatus, c.ApplyState, c.LastError)
	}
	return nil
}
