package browser

import (
	"fmt"
	"strings"
)

// CheckGate 按阈值汇总违规项；有任何一项即返回错误（CLI 以退出码 1 结束）。
//
// 阈值语义（经验线，不是浏览器标准）：单次换页累计 CLS > MaxSwitchCLS、
// 单次交互 > MaxInteractionCLS、换页未走 View Transition、交互目标未打开、
// 页面存在未捕获异常或失败请求，均判失败。视图切换只判断是否成功，不限制偏移。
func CheckGate(results []StepResult, issues []Issue, g GateConfig) error {
	var violations []string
	if len(results) == 0 {
		violations = append(violations, "没有执行任何场景")
	}
	seen := make(map[string]bool)
	for _, step := range results {
		seen[step.Kind] = true
	}
	for _, kind := range g.RequiredKinds {
		if !seen[kind] {
			violations = append(violations, fmt.Sprintf("必测场景未执行：%s", kind))
		}
	}
	for _, issue := range issues {
		violations = append(violations, fmt.Sprintf("页面故障 %s：%s（%s）", issue.Kind, issue.URL, issue.Detail))
	}
	for _, r := range results {
		switch r.Kind {
		case "页面切换":
			if r.Err != "" {
				violations = append(violations, fmt.Sprintf("换页 %s → %s：%s", r.From, r.Target, r.Err))
				continue
			}
			if !g.AllowVTSkip && r.VT != "active" {
				violations = append(violations, fmt.Sprintf("换页 %s → %s：VT=%s（期望 active）", r.From, r.Target, r.VT))
			}
			if r.CLS > g.MaxSwitchCLS {
				violations = append(violations, fmt.Sprintf("换页 %s → %s：CLS %.4f > %.4f（%s）", r.From, r.Target, r.CLS, g.MaxSwitchCLS, strings.Join(r.Sources, ", ")))
			}
		case "视图":
			if r.Err != "" || !r.Opened {
				violations = append(violations, fmt.Sprintf("视图 %s：未完成切换（%s）", r.From, r.Err))
			}
		default:
			if r.Err != "" {
				violations = append(violations, fmt.Sprintf("%s %s：%s", r.Kind, r.From, r.Err))
				continue
			}
			if !r.Opened {
				violations = append(violations, fmt.Sprintf("%s %s · %s：目标未打开", r.Kind, r.From, r.Target))
			}
			if r.CLS > g.MaxInteractionCLS {
				violations = append(violations, fmt.Sprintf("%s %s · %s：CLS %.4f > %.4f（%s）", r.Kind, r.From, r.Target, r.CLS, g.MaxInteractionCLS, strings.Join(r.Sources, ", ")))
			}
		}
	}
	if len(violations) > 0 {
		fmt.Printf("\n==== 门禁：未通过（%d 项）====\n", len(violations))
		limit := len(violations)
		if limit > 20 {
			limit = 20
		}
		for _, v := range violations[:limit] {
			fmt.Println("  ✗ " + v)
		}
		if len(violations) > limit {
			fmt.Printf("  … 其余 %d 项省略\n", len(violations)-limit)
		}
		return fmt.Errorf("交互门禁未通过：%d 项违规", len(violations))
	}
	fmt.Println("\n==== 门禁：通过 ====")
	return nil
}
