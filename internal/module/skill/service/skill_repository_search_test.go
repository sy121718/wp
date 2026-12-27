package skillservice

import (
	"os"
	"strings"
	"testing"

	"go_wp/pkg/skillrepo"
)

func TestRepositorySearchMotion(t *testing.T) {
	records := []skillrepo.Record{{File: "motion.csv", Line: 2, Text: "Category=Hover Micro-interaction · Keywords=hover, button"}, {File: "motion.csv", Line: 3, Text: "Category=Hover Micro-interaction · Keywords=hover, card, scale"}, {File: "motion.csv", Line: 5, Text: "Category=Scroll Reveal · Keywords=scroll, fade in"}, {File: "motion.csv", Line: 7, Text: "Category=Scroll Reveal · Keywords=scroll, pin, storytelling, scrollytelling"}, {File: "motion.csv", Line: 19, Text: "Category=Ambient · Keywords=glow, ambient, pulse"}, {File: "styles.csv", Text: "Style Category=Gaming"}}
	if file := os.Getenv("SKILL_REPO_ZIP"); file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		src, _ := skillrepo.ParseSource("https://github.com/nextlevelbuilder/ui-ux-pro-max-skill")
		pack, err := skillrepo.Parse(src, raw)
		if err != nil {
			t.Fatal(err)
		}
		records = pack.Records
	}
	for _, query := range []string{"游戏键盘官网，卡片悬浮放大、光影、滚动叙事", "gaming keyboard, card scale on hover, glow, scroll storytelling"} {
		hits := repositoryMatches(records, query, 6)
		var evidence string
		for _, hit := range hits {
			evidence += hit.Evidence[0] + " " + hit.Title + "\n"
			if strings.Contains(hit.Detail, "gsap.to(") {
				t.Fatal("混入脚本示例")
			}
		}
		t.Logf("%s\n%s", query, evidence)
		for _, marker := range []string{"motion.csv#3 ", "motion.csv#7 ", "motion.csv#19 ", "Gaming"} {
			if !strings.Contains(evidence, marker) {
				t.Error("漏召回", marker)
			}
		}
	}
}
