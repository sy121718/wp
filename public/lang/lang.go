// Package lang 是系统词条默认源的唯一维护源：public/lang/{zh-CN,en-US}/<module>.json。
//
// 本包只做两件事：go:embed 资源目录、把解析与摘要交给 pkg/i18n（`i18n.LoadSeed` / `i18n.SeedDigest`）。
// 类型、校验与归类规则住 pkg/i18n —— 依赖方向是 public -> pkg，pkg 不得 import public。
//
// JSON 是终态快照：条目按 key 升序、字段顺序固定、不写时间戳与自增 id，
// 这样同一份出厂词库在不同二进制之间可逐字节比较。
package lang

import (
	"embed"
	"sync"

	"go_wp/pkg/i18n"
)

//go:embed zh-CN/*.json en-US/*.json
var assets embed.FS

// 语言、范围与类型都是从 pkg/i18n 直透：资源在本目录，规则只有一份。
const (
	LangZhCN = i18n.LangZhCN
	LangEnUS = i18n.LangEnUS
)

const (
	ScopeResponse = i18n.ScopeResponse
	ScopeEnum     = i18n.ScopeEnum
	ScopeAdminUI  = i18n.ScopeAdminUI
	ScopeSiteUI   = i18n.ScopeSiteUI
)

type (
	Seed  = i18n.Seed
	File  = i18n.SeedFile
	Entry = i18n.SeedEntry
)

// ValidKey / ValidScope / ClassifyScope 直透 pkg/i18n 的唯一实现。
func ValidKey(key string) bool { return i18n.ValidKey(key) }

func ValidScope(scope string) bool { return i18n.ValidScope(scope) }

func ClassifyScope(key, category, remark string) string {
	return i18n.ClassifyScope(key, category, remark)
}

var (
	digestOnce   sync.Once
	cachedDigest string
	loadOnce     sync.Once
	cachedSeed   *i18n.Seed
	cachedErr    error
)

// Digest 返回内嵌种子的内容摘要（路径 + 内容，按路径排序）。
func Digest() string {
	digestOnce.Do(func() {
		d, err := i18n.SeedDigest(assets)
		if err != nil {
			panic("读取内嵌词库失败: " + err.Error())
		}
		cachedDigest = d
	})
	return cachedDigest
}

// Load 返回解析并校验过的内嵌种子。内嵌资源在整个进程生命周期内不变，
// 因此只解析一次；返回的 *i18n.Seed 是共享只读值，调用方不得修改。
func Load() (*i18n.Seed, error) {
	loadOnce.Do(func() {
		cachedSeed, cachedErr = i18n.LoadSeed(assets)
	})
	return cachedSeed, cachedErr
}

// ReadFile 读取一个内嵌词库文件原文（语言/模块.json），供门禁核对。
func ReadFile(name string) ([]byte, error) { return assets.ReadFile(name) }

// FS 暴露只读资源树，供组合根注入（i18n.SetSeed(lang.MustLoad())）。
func FS() embed.FS { return assets }

// MustLoad 是 MustLoad 风格入口：装配期加载失败即视为产物损坏。
func MustLoad() *i18n.Seed {
	seed, err := Load()
	if err != nil {
		panic("加载内嵌词库失败: " + err.Error())
	}
	return seed
}
