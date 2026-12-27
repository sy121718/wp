// Package geoip 通过用户配置的本地 MMDB 文件提供国家定位，不发起网络查询或下载。
package geoip

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	maxminddb "github.com/oschwald/maxminddb-golang/v2"
)

type Config struct {
	DatabasePath string `yaml:"database_path"`
}

// Status 只交付数据库状态，不包含服务器文件路径或任何访问者地址。
type Status struct {
	Enabled      bool      `json:"enabled"`
	Ready        bool      `json:"ready"`
	DatabaseType string    `json:"databaseType"`
	BuildTime    time.Time `json:"buildTime"`
	LookupErrors uint64    `json:"lookupErrors"`
}

// Reader 在启动时只打开一次数据库；读锁保证 Close 不会与 mmap 读取同时发生。
type Reader struct {
	mu     sync.RWMutex
	db     *maxminddb.Reader
	status Status
	errors atomic.Uint64
}

// Open 的空路径表示未启用。显式指定但不能读取、格式错误或非国家库时返回错误。
func Open(path string) (*Reader, error) {
	r := &Reader{}
	path = strings.TrimSpace(path)
	if path == "" {
		return r, nil
	}
	db, err := maxminddb.Open(path)
	if err != nil {
		return nil, errors.New("离线 GeoIP 数据库无法读取或格式无效")
	}
	kind := strings.ToLower(db.Metadata.DatabaseType)
	if !strings.Contains(kind, "country") && !strings.Contains(kind, "city") {
		_ = db.Close()
		return nil, errors.New("离线 GeoIP 数据库不包含国家或城市定位类型")
	}
	r.db = db
	r.status = Status{Enabled: true, Ready: true, DatabaseType: db.Metadata.DatabaseType, BuildTime: db.Metadata.BuildTime().UTC()}
	return r, nil
}

// CountryCode 只查询有效公网地址，缺失、私网及查询错误均返回未知国家。
func (r *Reader) CountryCode(address string) string {
	if r == nil {
		return ""
	}
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return ""
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.Zone() != "" {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.db == nil {
		return ""
	}
	var country string
	if err := r.db.Lookup(ip).DecodePath(&country, "country", "iso_code"); err != nil {
		r.errors.Add(1)
		return ""
	}
	if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		return ""
	}
	return country
}

func (r *Reader) Status() Status {
	if r == nil {
		return Status{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	s := r.status
	s.LookupErrors = r.errors.Load()
	return s
}

func (r *Reader) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db == nil {
		return nil
	}
	err := r.db.Close()
	r.db = nil
	r.status.Ready = false
	return err
}
