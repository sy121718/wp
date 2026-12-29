package articlelist

import (
	"strconv"

	"go_wp/pkg/builder/core"
)

// 自定义卡片由子节点决定是否使用封面。标准卡片只批量预取一次，不逐条查询媒体。
func (v *View) prepareCovers(p *Props, ctx *core.RenderContext) error {
	if ctx == nil || p == nil {
		return nil
	}
	var urls []string
	for i := range v.Cards {
		c := &v.Cards[i]
		if !c.ShowImage || len(c.Nodes) > 0 {
			continue
		}
		if i == 0 && ctx.HeroImageClaimed != nil && core.IsSafeURL(c.Image) {
			c.CoverHigh = ctx.ClaimHeroImage(p.Advanced.HideOn)
		}
		if ctx.AssetBatchProbe != nil {
			urls = append(urls, c.Image)
		}
	}
	if len(urls) == 0 {
		return nil
	}
	covers, err := ctx.AssetBatchProbe(urls)
	if err != nil {
		return err
	}
	sizes := coverSizes(p)
	for i := range v.Cards {
		c := &v.Cards[i]
		if c.ShowImage && len(c.Nodes) == 0 {
			c.Cover = covers[c.Image]
			c.CoverSizes = sizes
		}
	}
	return nil
}

// 封面按布局的列数估计宽度。父容器宽度与间距未知时按视口给出上界。
func coverSizes(p *Props) string {
	display := effectiveDisplay(p)
	if effectiveSkin(p) == SkinChess {
		return core.ImageSizes("min(48vw, 420px)", "min(48vw, 420px)", "100vw")
	}
	if display == DisplayList {
		if effectiveSkin(p) == SkinOverlay {
			return "100vw"
		}
		return core.ImageSizes("220px", "220px", "100vw")
	}
	slot := func(cols string) string {
		switch cols {
		case "2":
			return "50vw"
		case "4":
			return "25vw"
		case "5":
			return "20vw"
		case "3", "6":
			return "calc(100vw / " + cols + ")"
		default:
			return "100vw"
		}
	}
	if display == DisplayCarousel {
		d, t, m, _ := resolvePerView(p)
		return core.ImageSizes(slot(strconv.Itoa(d)), slot(strconv.Itoa(t)), slot(strconv.Itoa(m)))
	}
	desktop := slot(effectiveColumns(p))
	tablet, mobile := desktop, "100vw"
	switch p.ColumnsTablet {
	case "1", "2", "3":
		tablet = slot(p.ColumnsTablet)
	}
	if p.ColumnsMobile == "2" {
		mobile = slot(p.ColumnsMobile)
	}
	return core.ImageSizes(desktop, tablet, mobile)
}
