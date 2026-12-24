package aihttp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

const fabSessionKey = "admin-fab"

func fabSessionKeyOf(uid int64) string {
	return fabSessionKey + ":" + strconv.FormatInt(uid, 10)
}

const fabInputLimit = 4000

const fabContextQueryLimit = 300

const aiProviderEnabled = 1

// defaultModel 选出第一个可用供应商及其首个模型，供悬浮提问直接发问。
func (h *Handle) defaultModel(ctx context.Context) (providerKey, model string, ok bool) {
	if h.providers == nil {
		return "", "", false
	}
	list, err := h.providers.ListProviders(ctx)
	if err != nil {
		return "", "", false
	}
	for _, p := range list {
		if p.Status != aiProviderEnabled || !p.HasAPIKey || !aienums.IsSupportedProtocol(p.Protocol) || len(p.Models) == 0 {
			continue
		}
		key := strings.TrimSpace(p.ProviderKey)
		id := strings.TrimSpace(p.Models[0].ID)
		if key == "" || id == "" {
			continue
		}
		return key, id, true
	}
	return "", "", false
}

// composeFabInput 把发起页面上下文拼在问题前面；没有上下文时原样返回问题。
func composeFabInput(form *aidto.FabAskFormReq, input string) string {
	var b strings.Builder
	path := strings.TrimSpace(form.CtxPath)
	query := strings.TrimSpace(form.CtxQuery)
	title := strings.TrimSpace(form.CtxTitle)
	if path != "" || query != "" || title != "" {
		b.WriteString("（当前页面：")
		if title != "" {
			b.WriteString(title)
		}
		if path != "" {
			if title != "" {
				b.WriteString(" ")
			}
			b.WriteString(path)
		}
		if query != "" {
			q := query
			if len([]rune(q)) > fabContextQueryLimit {
				q = string([]rune(q)[:fabContextQueryLimit]) + "…（已截断）"
			}
			b.WriteString(q)
		}
		b.WriteString("）\n")
	}
	b.WriteString(input)
	return b.String()
}

// FabAskStream 是悬浮提问的 SSE 出口：逐轮推送文本，结束时给回答与提示。
func (h *Handle) FabAskStream(c *web.Ctx) {
	providerKey, model, ok := h.defaultModel(c.Request().Context())
	if !ok {
		writeFabStreamError(c, fabMsgText(c, aienums.MsgFabNoModel))
		return
	}
	ask, errKey := fabAskOf(c)
	if errKey != "" {
		writeFabStreamError(c, fabMsgText(c, errKey))
		return
	}
	flush := fabStreamFlusher(c)
	h.streamFabAnswer(c, ask, providerKey, model, flush)
}

// fabAskOf 绑定并归一悬浮提问表单：失败时回错误词条 key，由调用方按 SSE 出口写回。
func fabAskOf(c *web.Ctx) (*fabAsk, string) {
	form, err := binding.ParseForm[aidto.FabAskFormReq](c)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) || strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			return nil, aienums.MsgFabImageTooLarge
		}
		return nil, aienums.MsgFabEmptyInput
	}
	input := strings.TrimSpace(form.Input)
	if input == "" {
		return nil, aienums.MsgFabEmptyInput
	}
	truncated := false
	if runes := []rune(input); len(runes) > fabInputLimit {
		input = string(runes[:fabInputLimit])
		truncated = true
	}
	images, labels, imgErr := parseFabImages(form.Images, form.ImageLabels)
	if imgErr != nil {
		return nil, imgErr.Key
	}
	return &fabAsk{form: form, input: input, truncated: truncated, images: images, labels: labels}, ""
}

// fabAsk 是一次悬浮提问归一后的事实。
type fabAsk struct {
	form      *aidto.FabAskFormReq
	input     string
	truncated bool
	images    []string
	labels    []string
}

// streamFabAnswer 建立 SSE 响应并转发流式事件，最后补一条 done 提示。
func (h *Handle) streamFabAnswer(c *web.Ctx, ask *fabAsk, providerKey, model string, flush func(aidto.FabStreamChunk)) {
	res, err := h.sessions.SendMessageStream(c.Request().Context(), aidto.SendMessageReq{
		SessionKey:       fabSessionKeyOf(int64(builtin.CurrentUserID(c))),
		ProviderKey:      providerKey,
		Model:            model,
		AllowModelSwitch: true,
		Input:            composeFabInput(ask.form, ask.input),
		UserText:         ask.input,
		Images:           ask.images,
		ImageLabels:      ask.labels,
		UserID:           userID(c),
	}, func(ev aiservice.StreamEvent) {
		flush(aidto.FabStreamChunk{
			Kind:          ev.Kind,
			Text:          ev.Text,
			ActionConfirm: ev.ActionConfirm,
			Preview:       ev.Preview,
		})
	})
	if err != nil {
		flush(aidto.FabStreamChunk{Kind: "error", Text: fabMsgText(c, aienums.MsgFabFailed)})
		return
	}
	flush(aidto.FabStreamChunk{
		Kind:   "done",
		Answer: strings.TrimSpace(res.AssistantEvent.Content),
		Note:   fabDoneNote(c, res, ask.truncated),
	})
}

// fabStreamFlusher 先写出 SSE 响应头，再返回逐条推送的函数。
func fabStreamFlusher(c *web.Ctx) func(aidto.FabStreamChunk) {
	c.Writer().Header().Set("Content-Type", "text/event-stream")
	c.Writer().Header().Set("Cache-Control", "no-cache")
	c.Writer().Header().Set("Connection", "keep-alive")
	c.Writer().Header().Set("X-Accel-Buffering", "no")
	c.Writer().WriteHeader(http.StatusOK)
	_ = web.Flush(c.Writer())

	return func(chunk aidto.FabStreamChunk) {
		payload, err := json.Marshal(chunk)
		if err != nil {
			return
		}
		if _, werr := c.Writer().Write([]byte("data: " + string(payload) + "\n\n")); werr != nil {
			return
		}
		_ = web.Flush(c.Writer())
	}
}

// fabMsgText 按请求语言取一条事实文案。
func fabMsgText(c *web.Ctx, key string) string {
	return response.MsgText(c, facing.Msg{Key: key})
}

func fabDoneNote(c *web.Ctx, res *aidto.SendMessageResult, truncated bool) string {
	parts := make([]string, 0, 2)
	if truncated {
		parts = append(parts, response.MsgText(c, facing.Msg{Key: aienums.MsgFabTruncated}))
	}
	if n := len(res.ToolEvents); n > 0 {
		parts = append(parts, response.FillText(c, aienums.MsgFabTools, "这轮查了数据 {n} 次。", map[string]string{"n": strconv.Itoa(n)}))
	}
	return strings.Join(parts, " ")
}

// FabHistory 返回当前登录人的最近对话。
func (h *Handle) FabHistory(c *web.Ctx) (web.Result, error) {
	uid := int64(builtin.CurrentUserID(c))
	turns, err := h.sessions.RecentDialogue(c.Request().Context(), fabSessionKeyOf(uid), 0, uid)
	if err != nil {
		return nil, aiErrFact(err)
	}
	if turns == nil {
		turns = []aidto.DialogueTurn{}
	}
	return web.OK(aidto.FabHistoryResp{Items: turns}), nil
}

func writeFabStreamError(c *web.Ctx, text string) {
	c.Writer().Header().Set("Content-Type", "text/event-stream")
	c.Writer().Header().Set("Cache-Control", "no-cache")
	c.Writer().WriteHeader(http.StatusOK)
	payload, _ := json.Marshal(aidto.FabStreamChunk{Kind: "error", Text: text})
	_, _ = c.Writer().Write([]byte("data: " + string(payload) + "\n\n"))
	_ = web.Flush(c.Writer())
}

const (
	fabImageMaxCount = 4

	fabImageMaxBytes = 4 << 20

	fabImageDataPrefix = "data:image/"
)

type fabImageError struct {
	Key string
}

func parseFabImages(rawImages, rawLabels string) ([]string, []string, *fabImageError) {
	rawImages = strings.TrimSpace(rawImages)
	if rawImages == "" {
		return nil, nil, nil
	}
	var images []string
	if err := json.Unmarshal([]byte(rawImages), &images); err != nil {
		return nil, nil, &fabImageError{Key: aienums.MsgFabImageBadFormat}
	}

	images = nonEmptyStrings(images)
	if len(images) == 0 {
		return nil, nil, nil
	}
	if len(images) > fabImageMaxCount {
		return nil, nil, &fabImageError{Key: aienums.MsgFabImageTooMany}
	}
	for _, img := range images {
		if !strings.HasPrefix(img, fabImageDataPrefix) {
			return nil, nil, &fabImageError{Key: aienums.MsgFabImageBadFormat}
		}
		if len(img) > fabImageMaxBytes {
			return nil, nil, &fabImageError{Key: aienums.MsgFabImageTooLarge}
		}
	}

	var labels []string
	if strings.TrimSpace(rawLabels) != "" {
		_ = json.Unmarshal([]byte(rawLabels), &labels)
		labels = nonEmptyStrings(labels)
	}

	labels = alignLabels(labels, len(images))
	return images, labels, nil
}

func nonEmptyStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func alignLabels(labels []string, n int) []string {
	out := make([]string, n)
	for i := 0; i < n; i++ {
		if i < len(labels) {
			out[i] = labels[i]
			continue
		}
		out[i] = fabImageFallbackLabel
	}
	return out
}

const fabImageFallbackLabel = "图片"
