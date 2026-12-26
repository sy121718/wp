package aiservice

import (
	"context"
	"errors"
	"go_wp/pkg/database"
	"gorm.io/gorm"
	"regexp"
	"strings"

	aimodel "go_wp/internal/module/ai/model"
)

type memoryDirective struct {
	action, category, key, value string
}

var errMemoryPaused = errors.New("ai: memory paused")

var memoryField = regexp.MustCompile(`^([^：:=，。、；；]{1,40}?)(?:改成|改为|更新为|设为|是|：|:|=)(.+)$`)

// 只在用户直接要求或明确给出长期偏好时提炼单条。引用、附件、模型回复和多指令句不自动入库。
func parseMemoryDirective(text string) memoryDirective {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "。"))
	text = strings.TrimSpace(strings.TrimPrefix(text, "请"))
	switch text {
	case "开启自动记忆", "启用自动记忆", "恢复自动记忆":
		return memoryDirective{action: "resume"}
	case "关闭自动记忆", "停用自动记忆", "暂停自动记忆":
		return memoryDirective{action: "pause"}
	}
	if strings.ContainsAny(text, "?？\n\r；;“”") || mentions(text, "不要记", "不需要记", "然后", "同时", "如果", "例如", "比如", "这次", "本次", "暂时", "是否", "http://", "https://") {
		return memoryDirective{}
	}
	if v, ok := strings.CutPrefix(text, "忘记"); ok {
		key := memoryKey(v)
		if key != "" && !mentions(key, "所有", "全部", "当前", "之前", "吗", "什么", "密码", "验证码", "，", "、") {
			return memoryDirective{action: "forget", key: key}
		}
		return memoryDirective{}
	}
	value := text
	var remember bool
	for _, prefix := range []string{"帮我记住", "记住", "记下", "更新记忆", "请记住"} {
		if v, ok := strings.CutPrefix(text, prefix); ok {
			value = strings.TrimLeft(v, " ：:")
			remember = true
			break
		}
	}
	value = strings.TrimPrefix(value, "我的")
	category := "preference"
	for _, item := range []struct{ prefix, category string }{{"经验", "experience"}, {"事实", "fact"}, {"偏好", "preference"}} {
		if v, ok := strings.CutPrefix(value, item.prefix); ok {
			category = item.category
			value = strings.TrimLeft(v, " ：:是")
			break
		}
	}
	key := ""
	if parts := memoryField.FindStringSubmatch(value); len(parts) > 0 {
		key = memoryKey(parts[1])
		value = strings.TrimSpace(parts[2])
		if !remember && !((key == "回复风格" || key == "回复语言" || key == "称呼") && strings.HasPrefix(text, "把") && mentions(text, "改为", "改成", "更新为")) {
			return memoryDirective{}
		}
	} else {
		if !remember && !strings.HasPrefix(text, "以后都") && !strings.HasPrefix(text, "以后请") && !strings.HasPrefix(text, "我的偏好是") {
			return memoryDirective{}
		}
		switch {
		case mentions(value, "称呼我", "叫我"):
			key = "称呼"
		case mentions(value, "中文", "英文", "英语", "日语", "简体", "繁体"):
			key = "回复语言"
		case mentions(value, "回答", "回复", "简洁", "简短", "详细", "语气", "分点", "措辞"):
			key = "回复风格"
		default:
			if !remember {
				return memoryDirective{}
			}
			key = value
		}
	}
	if mentions(key, "品牌", "型号", "产品", "客群", "受众", "目标市场", "公司") && category == "preference" {
		category = "fact"
	}
	return memoryDirective{action: "save", category: category, key: key, value: strings.Join(strings.Fields(value), " ")}
}

func memoryKey(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "把"), "我的"))
	switch s {
	case "回答风格", "表达风格", "回复偏好", "语言风格", "偏好":
		return "回复风格"
	case "语言", "回答语言", "沟通语言":
		return "回复语言"
	case "品牌名称", "品牌名":
		return "品牌"
	}
	return strings.TrimSpace(s)
}

func (s *Service) handleMemoryDirective(ctx context.Context, k aimodel.MemoryScope, raw string) (string, error) {
	cmd := parseMemoryDirective(raw)
	if err := s.ValidateWorkbenchScope(ctx, k.OwnerID, k.ProjectID, k.SiteID); err != nil {
		return "", err
	}
	switch cmd.action {
	case "pause", "resume":
		paused := cmd.action == "pause"
		if err := s.m.PauseMemory(ctx, k, paused); err != nil {
			return "", err
		}
		if paused {
			return "已暂停当前范围的自动记忆和召回，已有记录保留在个人记忆管理中。", nil
		}
		return "已开启当前范围的自动记忆和召回。", nil
	case "forget":
		if len([]rune(cmd.key)) > 80 || RedactSensitiveText(cmd.key) != cmd.key {
			return "", ErrInvalidParam
		}
		return database.WithTx(ctx, s.m.DB(ctx), func(tx *gorm.DB) (string, error) {
			if _, err := s.m.LockMemorySettingTx(tx, k); err != nil {
				return "", err
			}
			rows, err := s.m.NamedMemoriesTx(tx, k, cmd.key)
			if err != nil {
				return "", err
			}
			if len(rows) == 0 {
				return "在当前范围没有找到该名称的个人记忆。", nil
			}
			if len(rows) > 1 {
				return "不同分类有同名记忆。请在个人记忆管理中选择要删除的记录。", nil
			}
			return "已忘记当前范围的这条个人记忆。", managerWriteResult(s.m.DeleteMemoryTx(tx, k, rows[0].ID, rows[0].Version))
		})
	case "save":
		if err := s.SavePersonalMemory(ctx, k.OwnerID, k.ProjectID, k.SiteID, cmd.category, cmd.key, cmd.value); err != nil {
			if errors.Is(err, errMemoryPaused) {
				return "当前范围已暂停自动记忆，未保存。可发送「开启自动记忆」恢复。", nil
			}
			return "", err
		}
		return "已保存当前范围的个人记忆。同名记录只保留最新内容。", nil
	}
	return "", ErrInvalidParam
}
