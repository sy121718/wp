package builder

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// 页面引用全局块时，块内文本在渲染期带克隆 ID，译文必须按块文档里的原始 ID 命中。
func TestL10nTranslatesReferencedBlockText(t *testing.T) {
	const blockDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"b1","type":"core.heading","props":{"text":"块内标题","tag":"h2"}}]}`
	blockPage, err := ParsePage([]byte(blockDoc))
	if err != nil {
		t.Fatalf("ParsePage(block): %v", err)
	}
	const pageDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ref1","type":"core.globalref","props":{"blockId":"blk-1"}}]}`
	page, err := ParsePage([]byte(pageDoc))
	if err != nil {
		t.Fatalf("ParsePage(page): %v", err)
	}
	hash, err := l10n.SourceHash("块内标题", l10n.KindPlain)
	if err != nil {
		t.Fatalf("SourceHash: %v", err)
	}
	snap := publish.NewL10nSnapshot([]publish.L10nRow{{
		EntityType: l10n.EntityBlock, EntityID: "blk-1",
		SlotPath: l10n.JoinPath("node", "b1", "text"), Lang: "en-US",
		FieldKind: string(l10n.KindPlain), Text: "Block headline", SourceHash: hash,
	}})
	res, err := Compile(page,
		WithComponentSet(i18nTestComponentSet(t)),
		WithLanguage("en-US"),
		WithBlockResolver(blockResolverFunc(func(id string) ([]*core.Node, error) {
			if id != "blk-1" {
				return nil, errors.New("未知块")
			}
			return blockPage.Root, nil
		})),
		WithL10nSnapshot(snap),
		WithL10nEntity(l10n.EntityRef{Type: l10n.EntityPage, ID: "p1"}),
	)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	html := string(res.HTML)
	if !strings.Contains(html, "Block headline") {
		t.Fatalf("块内文本应输出已审译文，实际 html=%s", html)
	}
	if strings.Contains(html, "块内标题") {
		t.Fatalf("块内文本不应保留原文，实际 html=%s", html)
	}
}
