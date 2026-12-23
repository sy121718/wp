package uploadprovider

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Config 声明上传组件与各 provider 的强类型配置。
type Config struct {
	Enabled           bool     `yaml:"enabled"`
	DefaultProvider   string   `yaml:"default_provider"`
	Provider          string   `yaml:"provider"`
	LocalDir          string   `yaml:"local_dir"`
	BaseURL           string   `yaml:"base_url"`
	MaxSize           string   `yaml:"max_size"`
	AllowedExtensions []string `yaml:"allowed_extensions"`
	AllowedMIMETypes  []string `yaml:"allowed_mime_types"`

	// 运行上下文字段（未显式配置 base_url 时，开发/测试模式用于推导本地地址）
	ServerMode string `yaml:"-"`
	ServerPort int    `yaml:"-"`
}

// ParseByteSize 解析如 "10MB" / "512KB" / "1048576" 的字节大小字符串。
func ParseByteSize(raw string) (int64, error) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if normalized == "" {
		return 0, fmt.Errorf("值不能为空")
	}
	units := []struct {
		suffix string
		scale  int64
	}{
		{suffix: "KB", scale: 1024},
		{suffix: "MB", scale: 1024 * 1024},
		{suffix: "GB", scale: 1024 * 1024 * 1024},
		{suffix: "B", scale: 1},
	}

	for _, unit := range units {
		if strings.HasSuffix(normalized, unit.suffix) {
			text := strings.TrimSpace(strings.TrimSuffix(normalized, unit.suffix))
			value, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return 0, err
			}
			if value <= 0 {
				return 0, fmt.Errorf("值必须大于 0")
			}
			if value > math.MaxInt64/unit.scale {
				return 0, fmt.Errorf("数值超出范围")
			}
			return value * unit.scale, nil
		}
	}

	value, err := strconv.ParseInt(normalized, 10, 64)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, fmt.Errorf("值必须大于 0")
	}
	return value, nil
}

type File struct {
	Filename    string
	Reader      io.Reader
	Size        int64
	ContentType string
}

type Request struct {
	Route        string
	Directory    string
	ObjectKey    string
	PreserveName bool
}

type RuntimeConfig struct {
	Mark      string
	Provider  string
	Endpoint  string
	Bucket    string
	Region    string
	BaseURL   string
	AccessKey string
	SecretKey string
	Extra     map[string]string
}

type Result struct {
	Provider string
	Key      string
	URL      string
	Size     int64
}

type Provider interface {
	Name() string
	Init(cfg Config) error
	Close() error
	Upload(ctx context.Context, cfg RuntimeConfig, file File, req Request) (Result, error)
}

// ObjectDeleter 是可选的对象删除能力，供上层在上传后校验失败（如超限）时回滚已写入对象。
type ObjectDeleter interface {
	Delete(ctx context.Context, cfg RuntimeConfig, objectKey string) error
}
