package database

import (
	"context"
	"errors"
	"go_wp/pkg/logger"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const defaultSQLSlowThreshold = 200 * time.Millisecond

type sceneGormLogger struct {
	inner         gormlogger.Interface
	scene         string
	slowThreshold time.Duration
}

func newSceneGormLogger(inner gormlogger.Interface, scene string, slowThreshold time.Duration) gormlogger.Interface {
	if scene == "" {
		return inner
	}
	if slowThreshold <= 0 {
		slowThreshold = defaultSQLSlowThreshold
	}
	return &sceneGormLogger{
		inner:         inner,
		scene:         scene,
		slowThreshold: slowThreshold,
	}
}

func (l *sceneGormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	return &sceneGormLogger{
		inner:         l.inner.LogMode(level),
		scene:         l.scene,
		slowThreshold: l.slowThreshold,
	}
}

func (l *sceneGormLogger) Info(ctx context.Context, msg string, data ...interface{}) {
	l.inner.Info(ctx, msg, data...)
}

func (l *sceneGormLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	l.inner.Warn(ctx, msg, data...)
}

func (l *sceneGormLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	l.inner.Error(ctx, msg, data...)
}

func (l *sceneGormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.inner.Trace(ctx, begin, fc, err)

	elapsed := time.Since(begin)
	hasErr := err != nil && !errors.Is(err, gorm.ErrRecordNotFound)
	isSlow := elapsed >= l.slowThreshold
	if !hasErr && !isSlow && !logger.DebugEnabled(l.scene) {
		return
	}

	sql, rows := fc()
	fields := map[string]interface{}{
		"sql":        sql,
		"rows":       rows,
		"elapsed_ms": elapsed.Milliseconds(),
	}

	// 用请求作用域构造条目：ctx 里带 request_id 时日志会带上它（异步任务与
	// httpclient 出站走同一条链路），慢查询因此能和一次请求对上。
	entry := logger.SceneCtx(l.scene, ctx).WithFields(fields)
	if hasErr {
		entry.Error(err, "sql execution error")
		return
	}

	if isSlow {
		entry.Warn("slow sql")
		return
	}

	entry.Debug("sql query")
}
