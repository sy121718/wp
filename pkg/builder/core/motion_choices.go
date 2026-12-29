package core

import "sort"

var allowedPointerEffect = map[string]bool{"": true, "magnet": true, "tilt": true, "light": true, "tilt-light": true}

// MotionChoices 直接从文档校验规则生成编辑器选项值域。顺序和各语言显示名称归检查器。
func MotionChoices() map[string][]string {
	choices := map[string][]string{}
	for field, set := range map[string]map[string]bool{
		"entrance": allowedEntrance, "entranceEasing": allowedEntranceEasing,
		"scrollStory": allowedScrollStory, "hoverEffect": allowedHoverEffect,
		"loopEffect": allowedLoopEffect, "activeEffect": allowedActiveEffect,
		"pointerEffect": allowedPointerEffect,
	} {
		for name, allowed := range set {
			if name != "" && allowed {
				choices[field] = append(choices[field], name)
			}
		}
		// 舞台仅提供分层时间线，不注册同名关键帧。
		if field == "scrollStory" && EffectAllowed(KindStory, "stage") {
			choices[field] = append(choices[field], "stage")
		}
		sort.Strings(choices[field])
	}
	return choices
}
