package imbotservice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	"go_wp/pkg/clock"
	"go_wp/pkg/crypto"
	"go_wp/pkg/im"
	"go_wp/pkg/logger"
)

type managedBot struct {
	driver im.Driver
	cancel context.CancelFunc
	done   chan struct{}
}

type deliveryInput struct {
	ProjectID  string
	BotID      string
	JobID      string
	BizType    string
	TargetType string
	TargetID   string
	Title      string
	Markdown   string
}

// RunRuntime 启动并维护所有启用 IM 机器人的长连接，直至 ctx 取消并等待退出。
func (s *Service) RunRuntime(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.rtMu.Lock()
	s.rtCtx = ctx
	s.rtMu.Unlock()

	bots, err := s.bots.ListEnabled(ctx)
	if err != nil {
		logger.Scene("imbot").Error(err, "加载启用机器人列表失败")
	} else {
		for _, b := range bots {
			s.startManagedBot(ctx, b)
		}
	}

	<-ctx.Done()
	s.stopAllManaged()
}

func (s *Service) botOpMutex(botID string) *sync.Mutex {
	s.botOpMu.Lock()
	defer s.botOpMu.Unlock()
	if s.botLocks == nil {
		s.botLocks = make(map[string]*sync.Mutex)
	}
	mu := s.botLocks[botID]
	if mu == nil {
		mu = &sync.Mutex{}
		s.botLocks[botID] = mu
	}
	return mu
}

// ReloadBot 按最新数据库状态启停单个机器人的长连接（供后台保存/启停后热更新）。
// 使用单机器人串行锁防止并发启停/删除将已停用或已删除机器人重新拉起成僵尸长连接。
func (s *Service) ReloadBot(ctx context.Context, botID string) {
	botID = strings.TrimSpace(botID)
	if s == nil || botID == "" {
		return
	}
	mu := s.botOpMutex(botID)
	mu.Lock()
	defer mu.Unlock()

	s.stopBotLocked(botID)

	s.rtMu.RLock()
	rtCtx := s.rtCtx
	s.rtMu.RUnlock()
	if rtCtx == nil || rtCtx.Err() != nil {
		return
	}

	bot, err := s.bots.Get(ctx, botID)
	if err != nil || bot.Status != imbotenums.StatusEnabled {
		return
	}
	s.startManagedBot(rtCtx, bot)
}

// StopBot 停止指定机器人的长连接并等待其退出。
func (s *Service) StopBot(botID string) {
	botID = strings.TrimSpace(botID)
	if s == nil || botID == "" {
		return
	}
	mu := s.botOpMutex(botID)
	mu.Lock()
	defer mu.Unlock()
	s.stopBotLocked(botID)
}

func (s *Service) stopBotLocked(botID string) {
	s.rtMu.Lock()
	m, ok := s.managed[botID]
	if ok {
		delete(s.managed, botID)
	}
	s.rtMu.Unlock()
	if ok {
		m.cancel()
		<-m.done
	}
}

// RuntimeStatus 返回单个机器人长连接的实时状态快照。
func (s *Service) RuntimeStatus(botID string) im.StatusSnapshot {
	if s == nil {
		return im.StatusSnapshot{State: im.StateDisconnected}
	}
	s.rtMu.RLock()
	m := s.managed[botID]
	s.rtMu.RUnlock()
	if m == nil || m.driver == nil {
		return im.StatusSnapshot{State: im.StateDisconnected}
	}
	return m.driver.Status()
}

func (s *Service) stopAllManaged() {
	s.rtMu.Lock()
	all := make([]*managedBot, 0, len(s.managed))
	for k, m := range s.managed {
		all = append(all, m)
		delete(s.managed, k)
	}
	s.rtMu.Unlock()

	var wg sync.WaitGroup
	for _, m := range all {
		m.cancel()
		wg.Add(1)
		go func(mb *managedBot) {
			defer wg.Done()
			<-mb.done
		}(m)
	}
	wg.Wait()
}

func (s *Service) startManagedBot(parent context.Context, bot *imbotmodel.BotEntity) {
	if bot == nil || bot.Status != imbotenums.StatusEnabled || parent.Err() != nil {
		return
	}
	drv, err := s.buildDriver(bot)
	if err != nil {
		logger.Scene("imbot").With("botId", bot.ID).Error(err, "构造 IM 驱动失败")
		return
	}

	botCtx, cancel := context.WithCancel(parent)
	mb := &managedBot{
		driver: drv,
		cancel: cancel,
		done:   make(chan struct{}),
	}

	// 先换表再在锁外等待旧协程退出，避免与 runBotLoop 回调内的 rtMu.RLock() 死锁。
	// 锁内再次核验 parent.Err()，防止 stopAllManaged 后误插入僵尸长连接。
	s.rtMu.Lock()
	if parent.Err() != nil {
		s.rtMu.Unlock()
		cancel()
		return
	}
	old := s.managed[bot.ID]
	s.managed[bot.ID] = mb
	s.rtMu.Unlock()

	if old != nil {
		old.cancel()
		<-old.done
	}

	go s.runBotLoop(botCtx, bot.ID, drv, mb.done)
}

func (s *Service) runBotLoop(ctx context.Context, botID string, drv im.Driver, done chan struct{}) {
	defer close(done)
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("imbot").With("botId", botID).With("panic", r).Error(nil, "IM 长连接协程发生 panic")
		}
	}()
	const initBackoff = 2 * time.Second
	backoff := initBackoff
	const maxBackoff = 60 * time.Second

	for ctx.Err() == nil {
		started := time.Now()
		err := drv.Connect(ctx, func(evCtx context.Context, ev im.InboundEvent) (handlerErr error) {
			defer func() {
				if r := recover(); r != nil {
					logger.Scene("imbot").With("botId", botID).With("panic", r).Error(nil, "处理 IM 入站事件发生 panic")
				}
			}()
			s.rtMu.RLock()
			fn := s.inFn
			s.rtMu.RUnlock()
			if fn != nil {
				if err := fn(evCtx, botID, ev); err != nil {
					logger.Scene("imbot").With("botId", botID).With("msgId", ev.MessageID).Error(err, "处理 IM 入站事件失败")
					return err
				}
			}
			return nil
		})
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) >= 30*time.Second {
			backoff = initBackoff
		}
		if err != nil {
			logger.Scene("imbot").With("botId", botID).With("err", err).Warn("IM 长连接断开，准备重连")
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (s *Service) buildDriver(bot *imbotmodel.BotEntity) (im.Driver, error) {
	if strings.TrimSpace(s.cipherSecret) == "" {
		return nil, imbotenums.Err(imbotenums.ErrImCipherNA)
	}
	secret, err := crypto.Decrypt(bot.SecretCipher, s.cipherSecret)
	if err != nil {
		return nil, err
	}
	return s.driverFactory(im.DriverConfig{
		Platform:  im.Platform(bot.Platform),
		AppID:     bot.AppID,
		AppSecret: secret,
		BaseURL:   bot.BaseURL,
	})
}

func (s *Service) deliverMessage(ctx context.Context, in deliveryInput) error {
	bot, err := s.bots.Get(ctx, in.BotID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return err
	}
	if bot.Status != imbotenums.StatusEnabled {
		return imbotenums.Err(imbotenums.ErrImBotOff)
	}

	s.rtMu.RLock()
	mb := s.managed[bot.ID]
	s.rtMu.RUnlock()

	var drv im.Driver
	if mb != nil && mb.driver != nil {
		drv = mb.driver
	} else {
		drv, err = s.buildDriver(bot)
		if err != nil {
			return err
		}
	}

	targetType := im.TargetUser
	if in.TargetType == imbotenums.TargetChat {
		targetType = im.TargetChat
	}

	res, sendErr := drv.Send(ctx, im.OutboundMessage{
		TargetType: targetType,
		TargetID:   in.TargetID,
		Title:      in.Title,
		Markdown:   in.Markdown,
	})

	status := imbotenums.DeliveryStatusOK
	errMsg := ""
	if sendErr != nil {
		status = imbotenums.DeliveryStatusFailed
		errMsg = sanitizeDeliveryErr(sendErr)
	}

	var projPtr, jobPtr *string
	if in.ProjectID != "" {
		p := in.ProjectID
		projPtr = &p
	}
	if in.JobID != "" {
		j := in.JobID
		jobPtr = &j
	}
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if lerr := s.logs.Create(logCtx, &imbotmodel.DeliveryLogEntity{
		ProjectID:      projPtr,
		BotID:          bot.ID,
		JobID:          jobPtr,
		BizType:        in.BizType,
		TargetType:     in.TargetType,
		TargetID:       in.TargetID,
		Title:          in.Title,
		ContentPreview: previewText(in.Markdown, 300),
		Status:         status,
		PlatformMsgID:  res.MessageID,
		ErrorMsg:       errMsg,
		CreatedAt:      clock.Now(ctx),
	}); lerr != nil {
		logger.Scene("imbot").With("botId", bot.ID).With("err", lerr).Warn("写入 IM 投递日志失败")
	}
	if sendErr != nil {
		return imbotenums.Err(imbotenums.ErrImSendFail)
	}
	return nil
}

const maxDeliveryErrRunes = 500

// sanitizeDeliveryErr 移除控制字符、无效 UTF-8 与疑似凭据片段，并截断到安全长度后落盘。
func sanitizeDeliveryErr(err error) string {
	if err == nil {
		return ""
	}
	cleaned := strings.ToValidUTF8(strings.ReplaceAll(err.Error(), "\x00", ""), "")
	cleaned = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, cleaned)
	lower := strings.ToLower(cleaned)
	for _, marker := range []string{"access_token=", "app_secret=", "secret=", "authorization:", "bearer "} {
		if idx := strings.Index(lower, marker); idx >= 0 {
			end := idx + len(marker)
			rest := cleaned[end:]
			stop := strings.IndexAny(rest, " \t&;,\"')")
			if stop < 0 {
				cleaned = cleaned[:end] + "[REDACTED]"
			} else {
				cleaned = cleaned[:end] + "[REDACTED]" + rest[stop:]
			}
			lower = strings.ToLower(cleaned)
		}
	}
	return previewText(cleaned, maxDeliveryErrRunes)
}

func previewText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return string([]rune(s)[:maxRunes]) + "…"
}
