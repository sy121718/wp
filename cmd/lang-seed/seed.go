package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gorm.io/gorm"

	"go_wp/config"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/public/lang"
)

type dbOptions struct {
	ConfigPath string
	Baseline   string
	Accept     bool
	Classify   bool
	Verify     bool
	Backfill   bool
	Write      bool
}

// runDBCommand 是词条种子在数据库侧的四个运维动作。
//
// 注意它只初始化配置与数据库，不跑 runtimeComponents：i18n 组件自身会做种子同步，
// 在摘要不匹配或未分类时拒绝启动，正好是 --accept / --classify 要修的状态。
func runDBCommand(opts dbOptions) error {
	ctx := context.Background()

	if err := config.Init(opts.ConfigPath); err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	snap, err := config.Current()
	if err != nil {
		return err
	}
	// 出厂词条资源在 public/lang（go:embed），解析归 pkg/i18n —— 本命令是组合根，显式注入。
	i18n.SetSeed(lang.MustLoad())
	if err := database.Init(snap.Database); err != nil {
		return fmt.Errorf("初始化数据库失败: %w", err)
	}
	defer func() {
		_ = database.Close()
	}()
	db, err := database.GetDB()
	if err != nil {
		return err
	}

	switch {
	case opts.Verify:
		return reportSeedDiff(ctx, db)
	case opts.Accept:
		if !opts.Write {
			return errors.New("--accept 会改水位，必须显式带 --write")
		}
		msg, err := i18n.AcceptSeed(ctx, db)
		if err != nil {
			return err
		}
		fmt.Println(msg)
		res, err := i18n.SyncDefaults(ctx, db)
		if err != nil {
			return err
		}
		fmt.Printf("同步完成：新增 %d、更新 %d、降级 %d、清理 %d、版本 %d\n",
			res.Inserted, res.Updated, res.Detached, res.Deleted, res.Revision)
		return nil
	case opts.Classify:
		if !opts.Write {
			return errors.New("--classify 会写库，必须显式带 --write")
		}
		baseline, err := loadBaseline(opts.Baseline)
		if err != nil {
			return err
		}
		res, err := i18n.ClassifySeed(ctx, db, baseline)
		if err != nil {
			return err
		}
		if res.AlreadyDone {
			fmt.Println("首次分类已完成，本次不做任何改动")
			return nil
		}
		fmt.Printf("首次分类完成：扫描 %d 行、运营改过 %d 行、属于种子 %d 行\n", res.Scanned, res.Customized, res.Seeded)
		fmt.Println("（接下来启动服务，或以 --accept 显式接受内嵌种子摘要，再由 SyncDefaults 补齐缺失词条）")
		return nil
	case opts.Backfill:
		if !opts.Write {
			return errors.New("--backfill-scope 会写库，必须显式带 --write")
		}
		n, err := i18n.BackfillScope(ctx, db)
		if err != nil {
			return err
		}
		fmt.Printf("scope 回填完成：改动 %d 行\n", n)
		return nil
	}
	return errors.New("没有指定数据库命令（--accept / --classify / --verify / --backfill-scope）")
}

func reportSeedDiff(ctx context.Context, db *gorm.DB) error {
	diffs, err := i18n.VerifySeed(ctx, db)
	if err != nil {
		return err
	}
	if len(diffs) == 0 {
		fmt.Println("对账通过：库中词条与内嵌种子一致")
		return nil
	}
	kinds := map[string]int{}
	for _, d := range diffs {
		kinds[d.Kind]++
	}
	names := make([]string, 0, len(kinds))
	for k := range kinds {
		names = append(names, k)
	}
	sort.Strings(names)
	fmt.Printf("对账差异 %d 处：", len(diffs))
	for i, k := range names {
		if i > 0 {
			fmt.Print("、")
		}
		fmt.Printf("%s=%d", k, kinds[k])
	}
	fmt.Println()
	const limit = 50
	for i, d := range diffs {
		if i >= limit {
			fmt.Printf("…… 其余 %d 处省略\n", len(diffs)-limit)
			break
		}
		fmt.Printf("  [%s] %s/%s %s\n", d.Kind, d.Lang, d.Key, d.Detail)
	}
	return nil
}

// loadBaseline 读「改动前的词库导出目录」（由 git 历史里的旧 schema 用 --from-schema 生成）。
// 目录形态与 public/lang 相同：<baseline>/<lang>/<module>.json。
func loadBaseline(dir string) (map[string]map[string]string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("--classify 需要 --baseline <改动前词库导出目录>：用 git 历史里的旧 schema 执行 --from-schema 生成，再指向它的输出目录")
	}
	langDirs, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取基线目录 %s 失败: %w", dir, err)
	}
	out := make(map[string]map[string]string, len(langDirs))
	for _, langDir := range langDirs {
		if !langDir.IsDir() {
			continue
		}
		dirPath := filepath.Join(dir, langDir.Name())
		files, err := os.ReadDir(dirPath)
		if err != nil {
			return nil, fmt.Errorf("读取基线语言目录 %s 失败: %w", dirPath, err)
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dirPath, f.Name()))
			if err != nil {
				return nil, fmt.Errorf("读取基线词库 %s 失败: %w", f.Name(), err)
			}
			var file lang.File
			if err := json.Unmarshal(raw, &file); err != nil {
				return nil, fmt.Errorf("解析基线词库 %s 失败: %w", f.Name(), err)
			}
			code := file.Lang
			if code == "" {
				code = langDir.Name()
			}
			if out[code] == nil {
				out[code] = make(map[string]string, len(file.Entries))
			}
			for _, e := range file.Entries {
				out[code][e.Key] = e.Value
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("基线目录 %s 里没有任何词库文件", dir)
	}
	return out, nil
}
