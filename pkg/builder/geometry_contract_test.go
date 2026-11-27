package builder_test

import (
	"go_wp/pkg/builder/components/button"
	"go_wp/pkg/builder/components/divider"
	"go_wp/pkg/builder/components/heading"
	"go_wp/pkg/builder/components/icon"
	"go_wp/pkg/builder/components/image"
	"go_wp/pkg/builder/components/shapedivider"
	"go_wp/pkg/builder/components/spacer"
	"go_wp/pkg/builder/components/video"
	"reflect"
	"testing"
)

func TestGeometryRootSingleAuthority(t *testing.T) {
	for _, sample := range []struct {
		value  any
		fields []string
	}{
		{image.Props{}, []string{"Width", "MaxWidth", "Height", "AspectRatio", "AspectRatioValue"}},
		{heading.Props{}, []string{"Width"}}, {spacer.Props{}, []string{"Height"}},
		{divider.Props{}, []string{"Width"}}, {video.Props{}, []string{"FullWidth", "Ratio"}},
		{icon.Props{}, []string{"Size"}}, {button.Props{}, []string{"FullWidth"}},
		{shapedivider.Props{}, []string{"Height"}},
	} {
		typ := reflect.TypeOf(sample.value)
		for _, name := range sample.fields {
			if _, ok := typ.FieldByName(name); ok {
				t.Errorf("%s.%s 与 advanced 根几何重复", typ.PkgPath(), name)
			}
		}
	}
}
