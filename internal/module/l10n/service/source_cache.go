package l10nservice

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/cache"
	"go_wp/pkg/l10n"
	"go_wp/pkg/task"
)

const (
	// sourceCacheTTL 是命中译文的进程内新鲜期。生效写路径在提交后精确失效，
	// TTL 只是旁路写入（实体清理等）的收敛兜底。
	sourceCacheTTL = 5 * time.Minute

	// sourceCacheMissingTTL 是「该字段该原文没有生效译文」的存活期。
	// 比正文短：新译文可能从任何入口写入，判定过期只是多回查一次库。
	sourceCacheMissingTTL = time.Minute
)

// sourceCacheKey 拼装内容译文读缓存键：l10n:{projectID}:{lang}:{field}:{hash}。
//
// field 与 TranslateSources 收到的 SourceTranslation.Field 同一口径（末段字段名），
// hash 是 l10n.SourceHash(source, l10n.KindPlain) 的结果。
func sourceCacheKey(projectID, lang, field, hash string) string {
	return "l10n:" + projectID + ":" + lang + ":" + field + ":" + hash
}

// newSourceCache 构造内容译文进程内热缓存。
func newSourceCache() *cache.LocalCache[string, string] {
	return cache.NewLocalCache[string, string](cache.LocalOptions[string, string]{
		Capacity: 4096,
		Shards:   8,
		TTL:      sourceCacheTTL,
	})
}

// slotFieldOf 取槽位路径的末段字段名。
//
// 内容译文按字段名寻址（与 l10n.ContextField 同一口径）：blocks/0/title 与 title
// 都落到 title 槽位，读路径也只按字段名查库。
func slotFieldOf(slotPath string) string {
	slotPath = strings.TrimSpace(slotPath)
	if i := strings.LastIndexByte(slotPath, '/'); i >= 0 {
		return slotPath[i+1:]
	}
	return slotPath
}

// sourceKeyOf 计算槽位对应的读缓存键；ok=false 表示该槽位不进缓存。
//
// 与读路径共用同一套过滤：原文不值得翻译或无法哈希的项从来没被缓存过，
// 失效时也不该造出一条不存在的键。
func sourceKeyOf(projectID, lang, slotPath, sourceText string) (string, bool) {
	if projectID == "" || strings.TrimSpace(lang) == "" || strings.TrimSpace(slotPath) == "" {
		return "", false
	}
	if !l10n.ShouldTranslate(sourceText) {
		return "", false
	}
	hash, err := l10n.SourceHash(sourceText, l10n.KindPlain)
	if err != nil {
		return "", false
	}
	return sourceCacheKey(projectID, lang, slotFieldOf(slotPath), hash), true
}

// invalidateSourceCacheAfterCommit 在本事务提交后删除该槽位对应的读缓存条目。
//
// 事中删除会让回滚留下脏缓存（事务回滚后库里还是旧值，缓存却被清空），
// 所以一律登记到 task.AfterCommit；ctx 不在事务作用域内时立即删除，
// 这样非事务调用方也能拿到一致结果。删除只针对精确 key，不整体清空。
func (s *Service) invalidateSourceCacheAfterCommit(txCtx context.Context, projectID, lang, slotPath, sourceText string) {
	if s == nil || s.sourceCache == nil {
		return
	}
	key, ok := sourceKeyOf(projectID, lang, slotPath, sourceText)
	if !ok {
		return
	}
	drop := func() { s.sourceCache.Delete(key) }
	if !task.AfterCommit(txCtx, drop) {
		drop()
	}
}

// txCtxOf 取事务句柄上承载提交后回调作用域的 ctx。
//
// rls.InProjectScopeTx / database.WithTx 用 task.EnterTxScope 生成新 ctx 并
// 通过 tx.WithContext 下传，只有这个 ctx 上的 task.AfterCommit 才会落到
// 最外层 COMMIT 之后；退化到调用方 ctx 时 AfterCommit 会 false 并立即执行。
func txCtxOf(tx *gorm.DB, fallback context.Context) context.Context {
	if tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		return tx.Statement.Context
	}
	return fallback
}
