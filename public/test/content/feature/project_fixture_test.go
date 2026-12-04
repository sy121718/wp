package feature

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/public/test/support"
)

// seedContentProject 建一个真实工程行：contents 的 project_id 有外键，
// feature 测试走真库，必须先把工程落下。
func seedContentProject(t *testing.T, db *gorm.DB) string {
	t.Helper()
	id := uuid.NewString()
	support.SeedProjectRow(t, db, id, "内容测试站点")
	return id
}
