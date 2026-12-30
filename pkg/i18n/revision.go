package i18n

import (
	"database/sql"
	"fmt"
	"time"

	"go_wp/pkg/database"

	"gorm.io/gorm"
)

func Revision() string {
	db, err := database.GetDB()
	if err != nil || db == nil {
		return ""
	}
	if revision, err := readRevision(db); err == nil && revision > 0 {
		return fmt.Sprintf("i18n-rev-%d", revision)
	}

	var latest sql.NullTime
	if err = db.Table("sys_i18n").Select("max(update_time) AS latest").Scan(&latest).Error; err != nil || !latest.Valid {
		return ""
	}
	return "i18n-max-" + latest.Time.UTC().Format(time.RFC3339Nano)
}

// 未登记版本时返回零，不能用最新更新时间判断删除或停用。
func readRevision(db *gorm.DB) (int64, error) {
	var row struct{ Revision int64 }
	err := db.Table("sys_i18n_revision").Select("revision").Where("id = ?", 1).Scan(&row).Error
	return row.Revision, err
}
