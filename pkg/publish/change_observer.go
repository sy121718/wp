package publish

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// PublicationChangeFunc 在发布访问面入口发生成功变更（激活、下线、原子目录切换）后被调用。
// spaceID 为不可变发布空间标识（站点 ID），paths 为已归一化的站点相对路径。
type PublicationChangeFunc func(spaceID string, paths []string)

type registeredObserver struct {
	id uint64
	fn PublicationChangeFunc
}

var (
	changeObserverSeq atomic.Uint64
	changeObserverMu  sync.RWMutex
	changeObservers   []registeredObserver
)

// RegisterChangeObserver 注册发布访问面变更观察者，并返回幂等注销函数（供组合根在 Stop 阶段回收）。
func RegisterChangeObserver(fn PublicationChangeFunc) func() {
	if fn == nil {
		return func() {}
	}
	id := changeObserverSeq.Add(1)
	changeObserverMu.Lock()
	changeObservers = append(changeObservers, registeredObserver{id: id, fn: fn})
	changeObserverMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			changeObserverMu.Lock()
			defer changeObserverMu.Unlock()
			for i := range changeObservers {
				if changeObservers[i].id == id {
					changeObservers = append(changeObservers[:i], changeObservers[i+1:]...)
					return
				}
			}
		})
	}
}

func (s *LocalPublicationStore) resolvedSpaceID() string {
	if s == nil {
		return ""
	}
	if id := strings.TrimSpace(s.SpaceID); id != "" {
		return id
	}
	clean := filepath.Clean(s.ActiveRoot)
	parent := filepath.Base(filepath.Dir(clean))
	if parent == "spaces" {
		if id := strings.TrimSpace(filepath.Base(clean)); id != "" && id != "." && id != string(filepath.Separator) {
			return id
		}
	}
	return ""
}

func (s *LocalPublicationStore) notifyChanged(paths ...string) {
	if len(paths) == 0 {
		return
	}
	spaceID := s.resolvedSpaceID()
	if spaceID == "" {
		return
	}
	changeObserverMu.RLock()
	if len(changeObservers) == 0 {
		changeObserverMu.RUnlock()
		return
	}
	snapshot := make([]PublicationChangeFunc, len(changeObservers))
	for i := range changeObservers {
		snapshot[i] = changeObservers[i].fn
	}
	changeObserverMu.RUnlock()

	clean := make([]string, 0, len(paths))
	for _, raw := range paths {
		if p, err := NormalizeURL(raw); err == nil {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return
	}
	for _, fn := range snapshot {
		fn(spaceID, clean)
	}
}
