package balancepoll

import (
	"math"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Question     string
	LeftLabel    string
	RightLabel   string
	LeftVotes    int
	RightVotes   int
	TotalVotes   int
	LeftPct      int
	RightPct     int
	LeftWeights  []int
	RightWeights []int
}

func BuildView(p *Props) View {
	leftLabel := strings.TrimSpace(p.LeftLabel)
	if leftLabel == "" {
		leftLabel = "选项 A"
	}
	rightLabel := strings.TrimSpace(p.RightLabel)
	if rightLabel == "" {
		rightLabel = "选项 B"
	}
	left := max(0, p.LeftVotes)
	right := max(0, p.RightVotes)
	total := left + right
	leftPct, rightPct := 50, 50
	if total > 0 {
		leftPct = int(math.Round(float64(left) * 100 / float64(total)))
		rightPct = 100 - leftPct
	}

	return View{
		Question:     strings.TrimSpace(p.Question),
		LeftLabel:    leftLabel,
		RightLabel:   rightLabel,
		LeftVotes:    left,
		RightVotes:   right,
		TotalVotes:   total,
		LeftPct:      leftPct,
		RightPct:     rightPct,
		LeftWeights:  weightSlice(leftPct, total > 0),
		RightWeights: weightSlice(rightPct, total > 0),
	}
}

func weightSlice(pct int, hasVotes bool) []int {
	if !hasVotes {
		return []int{1, 2}
	}
	n := int(math.Round(float64(pct) / 20.0))
	if n < 1 {
		n = 1
	} else if n > 5 {
		n = 5
	}
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-balancepoll"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "balancepoll", CompileCSS, BuildView)
}
