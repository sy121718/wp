package cacheprovider

import "github.com/redis/go-redis/v9"

type Config struct {
	ContextTimeoutEnabled bool     `yaml:"-"`
	Provider              string   `yaml:"provider"`
	Host                  string   `yaml:"host"`
	Port                  int      `yaml:"port"`
	Password              string   `yaml:"password"`
	DB                    int      `yaml:"db"`
	Addrs                 []string `yaml:"addrs"`
	Enabled               bool     `yaml:"enabled"`
}

type Provider interface {
	Init(cfg Config) error
	Close() error
	Client() (redis.UniversalClient, error)
	IsInited() bool
}
