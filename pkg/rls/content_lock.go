package rls

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const contentWriteLockSQL = "SELECT pg_advisory_xact_lock(hashtextextended($1, $2))"

const contentWriteLockKeyPrefix = "content.write:"

// ErrContentLockProjectMissing 表示内容写锁缺少合法工程号。
var ErrContentLockProjectMissing = errors.New("内容写锁缺少工程")

// LockProjectContentWrite 在调用方事务内取「工程内容写锁」。
//
// 块被引用后不允许转模板、菜单被引用后不允许删项这类复核，都必须与写入同事务并共享
// 这把锁：否则「锁内检查通过」与「提交后又有新引用」之间的窗口仍然存在。
// 同一工程的写方（页面 / 模板 / 块 / 菜单）都在写前先取它。
func LockProjectContentWrite(ctx context.Context, tx *gorm.DB, projectID string) error {
	if tx == nil {
		return ErrContentLockProjectMissing
	}
	parsed, err := uuid.Parse(strings.TrimSpace(projectID))
	if err != nil {
		return ErrContentLockProjectMissing
	}
	return tx.WithContext(ctx).Exec(contentWriteLockSQL, contentWriteLockKeyPrefix+parsed.String(), 0).Error
}
