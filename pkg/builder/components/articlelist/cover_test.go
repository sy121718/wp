package articlelist

import (
	"errors"
	"go_wp/pkg/builder/core"
	"testing"
)

func TestCoverSizesByLayout(t *testing.T) {
	for _, tc := range []struct {
		p    Props
		want string
	}{
		{Props{Columns: "auto"}, "100vw"},
		{Props{Columns: "4", ColumnsMobile: "2"}, "(max-width: 767px) 50vw, 25vw"},
		{Props{Display: DisplayPaged, Columns: "6", ColumnsTablet: "1"}, "(max-width: 1024px) 100vw, calc(100vw / 6)"},
		{Props{Display: DisplayCarousel, PerViewDesktop: 4, PerViewTablet: 2}, "(max-width: 1024px) 50vw, 25vw"},
		{Props{Display: DisplayList}, "(max-width: 767px) 100vw, 220px"},
		{Props{Display: DisplayList, Skin: SkinOverlay}, "100vw"},
		{Props{Skin: SkinChess}, "(max-width: 767px) 100vw, min(48vw, 420px)"},
	} {
		if got := coverSizes(&tc.p); got != tc.want {
			t.Errorf("封面宽度 %q，期望 %q", got, tc.want)
		}
	}
}

func TestCoverProbeOnlyForRenderedCovers(t *testing.T) {
	sentinel := errors.New("媒体读取失败")
	ctx := &core.RenderContext{HeroImageClaimed: new(bool), AssetBatchProbe: func(urls []string) (map[string]core.ImageCandidates, error) {
		if len(urls) != 1 || urls[0] != "/storage/visible.jpg" {
			t.Errorf("未渲染封面不应预取 %v", urls)
		}
		return nil, sentinel
	}}
	v := View{Cards: []CardView{
		{ShowImage: true, Image: "/storage/hidden.jpg", Nodes: []*core.NodeView{{}}},
		{ShowImage: false, Image: "/storage/disabled.jpg"},
	}}
	if err := v.prepareCovers(&Props{}, ctx); err != nil || *ctx.HeroImageClaimed {
		t.Fatalf("隐藏封面不应查询或提名 %v", err)
	}
	v.Cards = append(v.Cards, CardView{ShowImage: true, Image: "/storage/visible.jpg"})
	if err := v.prepareCovers(&Props{}, ctx); !errors.Is(err, sentinel) || *ctx.HeroImageClaimed {
		t.Fatalf("读取失败应上抛，后续卡片不应提名 %v", err)
	}
}
