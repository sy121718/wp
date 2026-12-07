package logger

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type SampleConfig struct {
	Enabled    bool `yaml:"enabled"`
	Initial    int  `yaml:"initial"`
	Thereafter int  `yaml:"thereafter"`
}

type CaptureConfig struct {
	SQL  bool `yaml:"sql"`
	HTTP bool `yaml:"http"`
}

type Config struct {
	Level       string            `yaml:"level"`
	Filename    string            `yaml:"filename"`
	BaseDir     string            `yaml:"base_dir"`
	Capture     CaptureConfig     `yaml:"capture"`
	MaxSize     int               `yaml:"max_size"`
	MaxBackups  int               `yaml:"max_backups"`
	MaxAge      int               `yaml:"max_age"`
	Compress    bool              `yaml:"compress"`
	Sample      SampleConfig      `yaml:"sample"`
	SceneLevels map[string]string `yaml:"scene_levels"`
}

func Init(c Config) error {
	next := runtimeConfig{
		baseDir:          defaultBaseDir,
		level:            zapcore.InfoLevel,
		sceneLevels:      map[string]zapcore.Level{},
		sampleEnabled:    false,
		sampleInitial:    100,
		sampleThereafter: 100,
		maxAge:           30,
	}

	if baseDir := strings.TrimSpace(c.BaseDir); baseDir != "" {
		next.baseDir = baseDir
	}
	next.level = parseLevel(c.Level)
	if c.MaxAge > 0 {
		next.maxAge = c.MaxAge
	}
	next.sampleEnabled = c.Sample.Enabled
	if c.Sample.Initial > 0 {
		next.sampleInitial = c.Sample.Initial
	}
	if c.Sample.Thereafter > 0 {
		next.sampleThereafter = c.Sample.Thereafter
	}
	if len(c.SceneLevels) > 0 {
		next.sceneLevels = make(map[string]zapcore.Level, len(c.SceneLevels))
		for scene, levelText := range c.SceneLevels {
			next.sceneLevels[normalizeScene(scene)] = parseLevel(levelText)
		}
	}

	next.baseDir = filepath.Clean(next.baseDir)
	if err := os.MkdirAll(next.baseDir, 0o755); err != nil {
		return fmt.Errorf("创建日志目录失败: %w", err)
	}

	mu.Lock()
	cfg = next
	inited = true
	mu.Unlock()

	if err := clearSceneLoggers(); err != nil {
		return fmt.Errorf("清理旧 logger 失败: %w", err)
	}
	return nil
}

func Close() error {
	mu.Lock()
	inited = false
	cfg = runtimeConfig{}
	mu.Unlock()
	return clearSceneLoggers()
}

func getSceneLogger(scene string) (*zap.Logger, error) {
	scene = normalizeScene(scene)

	if value, ok := sceneLoggers.Load(scene); ok {
		if lg, castOK := value.(*zap.Logger); castOK {
			return lg, nil
		}
	}

	lg, closer, err := newSceneLogger(scene)
	if err != nil {
		return nil, err
	}

	actual, loaded := sceneLoggers.LoadOrStore(scene, lg)
	if loaded {
		if err := syncOneLogger(scene, lg); err != nil {
			log.Printf("关闭重复创建的 logger 失败, scene=%s, err=%v", scene, err)
		}
		if closer != nil {
			if err := closer.Close(); err != nil {
				log.Printf("关闭重复创建的 logger writer 失败, scene=%s, err=%v", scene, err)
			}
		}
		if existing, ok := actual.(*zap.Logger); ok {
			return existing, nil
		}
	} else if closer != nil {
		sceneClosers.Store(scene, closer)
	}
	return lg, nil
}

func clearSceneLoggers() error {
	var syncErr error
	sceneLoggers.Range(func(key, value any) bool {
		if lg, ok := value.(*zap.Logger); ok {
			err := syncOneLogger(key, lg)
			syncErr = errors.Join(syncErr, err)
		}
		if closer, ok := sceneClosers.Load(key); ok {
			if c, castOK := closer.(io.Closer); castOK {
				err := c.Close()
				syncErr = errors.Join(syncErr, err)
			}
			sceneClosers.Delete(key)
		}
		sceneLoggers.Delete(key)
		return true
	})
	return syncErr
}

func ensureInited() error {
	mu.RLock()
	currentInited := inited
	mu.RUnlock()
	if currentInited {
		return nil
	}

	return fmt.Errorf("logger 未初始化，请先调用 logger.Init()")
}

func Ready() error {
	return ensureInited()
}

func syncOneLogger(scene any, lg *zap.Logger) error {
	if lg == nil {
		return nil
	}
	if err := lg.Sync(); err != nil {
		return fmt.Errorf("刷新场景日志失败, scene=%v: %w", scene, err)
	}
	return nil
}
