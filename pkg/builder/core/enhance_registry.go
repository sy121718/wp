package core

import (
	"regexp"
	"slices"
	"strings"
	"sync"
)

type EnhanceBlock struct {
	Fns []string

	Feats []string

	Source string

	// DeferViewport 为 true 时，首屏只对已在视口附近（±250px）的节点立即初始化，
	// 其余视口外节点由 IntersectionObserver 在滚近视口时再初始化。
	DeferViewport bool
}

var (
	enhanceBlocksMu sync.RWMutex
	ownEnhanceList  []EnhanceBlock
)

var (
	enhanceFunction = regexp.MustCompile(`^[a-zA-Z_$][a-zA-Z0-9_$]*$`)
	enhanceFeature  = regexp.MustCompile(`^data-[a-z0-9_-]+$`)
)

func (b EnhanceBlock) clone() EnhanceBlock {
	b.Fns = slices.Clone(b.Fns)
	b.Feats = slices.Clone(b.Feats)
	return b
}

func RegisterEnhanceBlock(b EnhanceBlock) {
	enhanceBlocksMu.Lock()
	defer enhanceBlocksMu.Unlock()
	ownEnhanceList = appendEnhanceBlock(ownEnhanceList, b)
}

func appendEnhanceBlock(blocks []EnhanceBlock, b EnhanceBlock) []EnhanceBlock {
	if len(b.Fns) == 0 || len(b.Feats) == 0 || strings.TrimSpace(b.Source) == "" {
		panic("core.RegisterEnhanceBlock: 必须声明函数、触发特征和增强源码")
	}
	for i, fn := range b.Fns {
		if !enhanceFunction.MatchString(fn) || slices.Contains(b.Fns[:i], fn) {
			panic("core.RegisterEnhanceBlock: 无效或重复的函数 " + fn)
		}
		for _, ex := range blocks {
			if slices.Contains(ex.Fns, fn) {
				panic("core.RegisterEnhanceBlock: 重复注册 " + fn)
			}
		}
	}
	for i, feat := range b.Feats {
		if !enhanceFeature.MatchString(feat) || slices.Contains(b.Feats[:i], feat) {
			panic("core.RegisterEnhanceBlock: 无效或重复的特征 " + feat)
		}
	}
	return append(blocks, b.clone())
}

func OwnedEnhanceBlocks() []EnhanceBlock {
	enhanceBlocksMu.RLock()
	defer enhanceBlocksMu.RUnlock()
	out := make([]EnhanceBlock, len(ownEnhanceList))
	for i, b := range ownEnhanceList {
		out[i] = b.clone()
	}
	return out
}

// MatchingEnhanceBlocks 按登记顺序选取命中任一属性的块；同块多次命中也只复制一份。
func MatchingEnhanceBlocks(attrs map[string]struct{}) []EnhanceBlock {
	if len(attrs) == 0 {
		return nil
	}
	enhanceBlocksMu.RLock()
	defer enhanceBlocksMu.RUnlock()
	var out []EnhanceBlock
	for _, b := range ownEnhanceList {
		for _, name := range b.Feats {
			if _, hit := attrs[name]; hit {
				out = append(out, b.clone())
				break
			}
		}
	}
	return out
}
