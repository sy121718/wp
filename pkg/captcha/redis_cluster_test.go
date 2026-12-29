//go:build rediscluster

package captcha

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"

	"go_wp/pkg/auth"
	"go_wp/pkg/cache"
	cacheprovider "go_wp/pkg/cache/provider"
	"go_wp/pkg/cache/riskredis"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/risk"
)

// go test -tags rediscluster -race -count=1 -run '^TestSecurityRedisCluster$' ./pkg/captcha
// 仅使用本测试启动的六个独立进程。临时密码隔离其它进程，禁止读取已有应用配置。
func TestSecurityRedisCluster(t *testing.T) {
	if err := logger.Init(logger.Config{BaseDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := logger.Close(); err != nil {
			t.Error(err)
		}
	})
	nodes, cfg := securityCluster(t)
	connect := func() redis.UniversalClient {
		p := cacheprovider.NewRedisProvider()
		if err := p.Init(cfg); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := p.Close(); err != nil {
				t.Error(err)
			}
		})
		c, err := p.Client()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := c.(*redis.ClusterClient); !ok {
			t.Fatal("未装配集群客户端")
		}
		return c
	}
	a, b := connect(), connect()
	ctx := t.Context()
	t.Run("session", func(t *testing.T) {
		if err := cache.Init(cfg); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := cache.Close(); err != nil {
				t.Error(err)
			}
		})
		if err := a.HSet(ctx, "test:wrong", "a", "b").Err(); err != nil {
			t.Fatal(err)
		}
		if _, err := cache.MGetBytes(ctx, "missing", "test:wrong"); err == nil || !strings.Contains(err.Error(), "WRONGTYPE") {
			t.Fatalf("未命中掩盖读取失败 %v", err)
		}
		session := &auth.UserSession{ID: 17, SessionID: "fixture-handle"}
		if err := auth.SaveUserSession(ctx, session, time.Minute); err != nil {
			t.Fatal(err)
		}
		cs := &auth.CookieSession{SessionID: session.SessionID}
		for _, uid := range []uint64{0, 17} {
			cs.UserID = uid
			if got, key, err := auth.VerifyCookieSession(ctx, cs); got == nil || got.ID != session.ID || key != "" || err != nil {
				t.Errorf("校验会话 %d %s %v", uid, key, err)
			}
		}
		if err := auth.BlockUser(ctx, 17, time.Now().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if got, key, err := auth.VerifyCookieSession(ctx, cs); got != nil || key != enums.ErrForcedLogout || err != nil {
			t.Errorf("封禁 %s %v", key, err)
		}
		if err := auth.DeleteUserSession(ctx, 17); err != nil {
			t.Error(err)
		}
		if err := auth.UnblockUser(ctx, 17); err != nil {
			t.Fatal(err)
		}
		if got, key, err := auth.VerifyCookieSession(ctx, cs); got != nil || key != enums.ErrSessionExpired || err != nil {
			t.Errorf("注销 %s %v", key, err)
		}
	})
	detector := func(c redis.UniversalClient) *risk.Detector {
		d := risk.NewSharedDetector([]byte(strings.Repeat("k", 32)), riskredis.New(c))
		d.Configure(risk.Features{Reputation: true, ReputationDays: 30, Windows: true, Correlation: true, Scoring: true})
		return d
	}
	left, right := detector(a), detector(b)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	subject := risk.Subject{Project: "p", Site: "s", Account: "fixture"}
	in := risk.Signals{IP: "192.0.2.33", UserAgent: "test"}
	for i := range 5 {
		d := []*risk.Detector{left, right}[i%2]
		d.Begin(now, risk.SiteLogin, subject, in).Finish(401)
	}
	if !right.Begin(now, risk.SiteLogin, subject, in).Throttle {
		t.Fatal("跨节点回填未触发限流")
	}
	if r := right.Begin(now.Add(24*time.Hour), risk.SiteLogin, subject, in); r.Score != 30 || r.Throttle || r.Challenge || !slices.Contains(r.Reasons, "device_history") {
		t.Fatal("跨日信誉异常", r)
	}
	if left.StoreFailures()+right.StoreFailures() != 0 {
		t.Fatal("正常集群意外降级")
	}
	t.Log("两客户端跨实例失败回填、限流及三十日信誉通过")

	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "test", SecretSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	bind := fmt.Sprintf(`{"17":"%s"}`, key.Secret())
	otpA, err := auth.NewAdminTOTP(bind, a)
	if err != nil {
		t.Fatal(err)
	}
	otpB, err := auth.NewAdminTOTP(bind, b)
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := otpA.Verify(ctx, 17, code); err != nil {
		t.Fatal(err)
	}
	imageService := func(c redis.UniversalClient) *CaptchaService {
		images, err := NewSharedImages(c, strings.Repeat("x", 32))
		if err != nil {
			t.Fatal(err)
		}
		return &CaptchaService{config: &Config{SharedImages: images, Length: 6, ExpireTime: time.Minute}}
	}
	imgA, imgB := imageService(a), imageService(b)
	id, answer, err := imgA.IssueDigits(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 只替换外部服务响应，回执核销走真实集群。生产密钥与真实用户数据均不参与。
	human := func(c redis.UniversalClient) *Turnstile {
		v, err := NewTurnstile("site", "test-secret", "admin.example.org", c)
		if err != nil {
			t.Fatal(err)
		}
		v.client = turnstileClient(turnstileTransport(func(*http.Request) (*http.Response, error) { return turnstileReply(200, turnstileOK), nil }))
		return v
	}
	humanA, humanB := human(a), human(b)
	if err := humanA.Verify(ctx, "receipt", ""); err != nil {
		t.Fatal(err)
	}
	// 让存放已消费动态码的分片执行受控主从切换，保持应用连接池不变。
	slot, err := nodes[cfg.Addrs[0]].ClusterKeySlot(ctx, "user:totp:{17}:step").Result()
	if err != nil {
		t.Fatal(err)
	}
	primary, replica := clusterOwners(t, nodes[cfg.Addrs[0]], int(slot))
	if err := nodes[replica].ClusterFailover(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	awaitCluster(t, nodes, func(slots []redis.ClusterSlot) bool {
		for _, part := range slots {
			if part.Start <= int(slot) && part.End >= int(slot) {
				return part.Nodes[0].Addr == replica
			}
		}
		return false
	})
	t.Logf("槽 %d 受控切换 %s → %s", slot, primary, replica)
	if status, _ := facing.StatusOf(otpB.Verify(ctx, 17, code)); status != 401 {
		t.Fatal("切换后动态码重放状态错误", status)
	}
	if status, _ := facing.StatusOf(humanB.Verify(ctx, "receipt", "")); status != 403 {
		t.Fatal("人机回执重放状态错误", status)
	}
	if ok, err := imgB.VerifyImage(ctx, id, answer); err != nil || !ok {
		t.Fatal("跨实例图形题失败", err)
	}
	if ok, err := imgA.VerifyImage(ctx, id, answer); err != nil || ok {
		t.Fatal("图形题重复消费", err)
	}
	if !left.Begin(now, risk.SiteLogin, subject, in).Throttle || left.StoreFailures() != 0 {
		t.Fatal("切换后共享风控异常")
	}
	t.Log("动态码、人机回执和图形题均仅消费一次，原连接池恢复读写")

	for _, node := range nodes {
		if err := node.ClientPause(ctx, 2*time.Second).Err(); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	fallback := left.Begin(now, risk.SiteLogin, subject, in)
	elapsed := time.Since(start)
	// 本地仅收到三次失败，不得叠加共享历史。
	if fallback.Throttle || fallback.Score != 45 || left.StoreFailures() != 1 || elapsed > 500*time.Millisecond {
		t.Fatal("集群不可用时未按预算降级", elapsed, fallback, left.StoreFailures())
	}
	if _, _, err := imgA.IssueDigits(ctx); err == nil {
		t.Fatal("图形题存储中断仍签发")
	} else if status, _ := facing.StatusOf(err); status != 503 {
		t.Fatal(status)
	}
	if status, _ := facing.StatusOf(otpA.Verify(ctx, 17, code)); status != 503 {
		t.Fatal("动态码存储中断未拒绝", status)
	}
	if status, _ := facing.StatusOf(humanB.Verify(ctx, "new-receipt", "")); status != 503 {
		t.Fatal("人机验证存储中断未拒绝", status)
	}
	t.Logf("停顿时风控等待 %s 后使用本机历史，图形题、动态码和人机验证均返回 503", elapsed)
	time.Sleep(2 * time.Second)
	if !left.Begin(now, risk.SiteLogin, subject, in).Throttle || left.StoreFailures() != 1 {
		t.Fatal("集群恢复后未恢复共享判断")
	}
}

func clusterOwners(t *testing.T, node *redis.Client, slot int) (string, string) {
	t.Helper()
	slots, err := node.ClusterSlots(t.Context()).Result()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range slots {
		if s.Start <= slot && s.End >= slot && len(s.Nodes) == 2 {
			return s.Nodes[0].Addr, s.Nodes[1].Addr
		}
	}
	t.Fatal("缺少目标槽的主从节点")
	return "", ""
}

func awaitCluster(t *testing.T, nodes map[string]*redis.Client, ready func([]redis.ClusterSlot) bool) {
	t.Helper()
	for start := time.Now(); time.Since(start) < 20*time.Second; time.Sleep(100 * time.Millisecond) {
		ok := true
		for _, n := range nodes {
			info, err := n.ClusterInfo(t.Context()).Result()
			if err != nil || !strings.Contains(info, "cluster_state:ok") {
				ok = false
				break
			}
			slots, err := n.ClusterSlots(t.Context()).Result()
			if err != nil || len(slots) != 3 || !ready(slots) {
				ok = false
				break
			}
			for _, s := range slots {
				if len(s.Nodes) != 2 {
					ok = false
					break
				}
			}
		}
		if ok {
			return
		}
	}
	t.Fatal("临时集群未完成三主三从收敛")
}

func securityCluster(t *testing.T) (map[string]*redis.Client, cacheprovider.Config) {
	t.Helper()
	nodes := make(map[string]*redis.Client)
	cfg := cacheprovider.Config{Password: rand.Text(), ContextTimeoutEnabled: true}
	for range 6 {
		dir := t.TempDir()
		port := clusterPort(t)
		cmd := exec.Command("redis-server", "-")
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(fmt.Sprintf("bind 127.0.0.1\nport %d\nrequirepass %s\nmasterauth %s\ncluster-enabled yes\ncluster-announce-ip 127.0.0.1\ncluster-node-timeout 3000\nrepl-diskless-sync-delay 0\nsave \"\"\n", port, cfg.Password, cfg.Password))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := cmd.Process.Kill(); err != nil {
				t.Error(err)
			}
			if err := cmd.Wait(); err != nil && cmd.ProcessState.ExitCode() != -1 {
				t.Error(err)
			}
		})
		addr := "127.0.0.1:" + strconv.Itoa(port)
		c := redis.NewClient(&redis.Options{Addr: addr, Password: cfg.Password, MaxRetries: -1, DialTimeout: time.Second})
		t.Cleanup(func() {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		})
		for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
			if err := c.Ping(t.Context()).Err(); err == nil {
				break
			} else if time.Since(start) > 4*time.Second {
				t.Fatal(err)
			}
		}
		cfg.Addrs = append(cfg.Addrs, addr)
		nodes[addr] = c
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	args := append([]string{"--cluster", "create", "--cluster-replicas", "1", "--cluster-yes"}, cfg.Addrs...)
	cli := exec.CommandContext(ctx, "redis-cli", args...)
	cli.Env = append(os.Environ(), "REDISCLI_AUTH="+cfg.Password)
	if out, err := cli.CombinedOutput(); err != nil {
		t.Fatalf("创建临时集群失败 %v %s", err, out)
	}
	awaitCluster(t, nodes, func([]redis.ClusterSlot) bool { return true })
	return nodes, cfg
}

// 同时检查客户端和集群总线端口。启动后由专用认证口令校验进程归属。
func clusterPort(t *testing.T) int {
	t.Helper()
	for range 128 {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		if err := ln.Close(); err != nil {
			t.Fatal(err)
		}
		if port > 55535 {
			continue
		}
		bus, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port+10000))
		if err != nil {
			continue
		}
		if err := bus.Close(); err != nil {
			t.Fatal(err)
		}
		return port
	}
	t.Fatal("无法分配临时集群端口")
	return 0
}
