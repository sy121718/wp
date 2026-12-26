package support

import (
	"strconv"
	"testing"

	"gorm.io/gorm"

	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/public/lang"
)

// NewI18nTestDB 让词库全局读写与夹具使用同一个临时库。调用方按测试场景决定何时初始化缓存。
func NewI18nTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if _, err := database.GetDB(); err == nil {
		t.Fatal("词库测试需要独占全局数据库句柄")
	}
	db := NewMigratedPGTestDB(t)
	ep := localPGEndpoint()
	port, err := strconv.Atoi(ep.Port)
	if err != nil {
		t.Fatalf("解析测试库端口失败：%v", err)
	}
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatalf("读取测试库名失败：%v", err)
	}
	i18n.SetSeed(lang.MustLoad())
	if err := database.Init(database.Config{
		Driver: "postgres", ServerMode: "test", DBName: name,
		Host: ep.Host, Port: port, User: ep.User, Password: ep.Password,
		MaxIdleConns: 1, MaxOpenConns: 2,
	}); err != nil {
		t.Fatalf("初始化词库测试数据库失败：%v", err)
	}
	t.Cleanup(func() {
		if err := i18n.Close(); err != nil {
			t.Errorf("关闭词库失败：%v", err)
		}
		if err := database.Close(); err != nil {
			t.Errorf("关闭词库数据库失败：%v", err)
		}
	})
	return db
}
