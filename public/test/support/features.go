package support

import (
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

// EnableFeatures 在装配测试应用之前为指定工程与站点授予功能。不会改变同工程其余站点的本地配置。
func EnableFeatures(t *testing.T, db *gorm.DB, projectID, siteID string, mask projectcontract.FeatureSet) {
	t.Helper()
	err := rls.InProjectScope(t.Context(), db, projectID, func(tx *gorm.DB) error {
		for _, target := range []struct {
			query *gorm.DB
			bits  projectcontract.FeatureSet
		}{
			{tx.Table("projects").Where("id = ?", projectID), mask},
			{tx.Table("sites").Where("project_id = ? AND id = ?", projectID, siteID), mask &^ projectcontract.FeatureProjectOnly},
		} {
			if target.bits == 0 {
				continue
			}
			res := target.query.Update("feature_mask", gorm.Expr("feature_mask | ?", int64(target.bits)))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				t.Fatalf("功能夹具找不到指定工程或站点 %s %s", projectID, siteID)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
