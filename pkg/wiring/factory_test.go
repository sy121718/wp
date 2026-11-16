package wiring

import (
	"strings"
	"testing"
)

type factoryProbeA interface{ Name() string }
type factoryProbeB interface{ Name() string }

type probeValue struct{ name string }

func (p probeValue) Name() string { return p.name }

const (
	probeKeyA Key = "test.probe-a"
	probeKeyB Key = "test.probe-b"
	probeKeyC Key = "test.probe-c"
)

func TestMustBuildsOnDemand(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	builds := 0
	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA {
		builds++
		return probeValue{name: "a"}
	})

	caps := New()
	if v, ok := caps.Get(probeKeyA); ok {
		t.Fatalf("Get 不应触发构造，实际得到了 %v", v)
	}

	got := Must[factoryProbeA](caps, probeKeyA)
	if got.Name() != "a" {
		t.Fatalf("首次取用应构造实例，得到 %q", got.Name())
	}
	if builds != 1 {
		t.Fatalf("构造函数应执行一次，实际 %d 次", builds)
	}

	Must[factoryProbeA](caps, probeKeyA)
	if builds != 1 {
		t.Fatalf("已构造的能力不应重复构造，实际 %d 次", builds)
	}
}

func TestBootKeepsSingleProvidedEntry(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	// 装配入口在构造函数末尾自己 Provide 一次，容器写回时不能再登记一遍。
	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA {
		v := probeValue{name: "a"}
		c.Provide(probeKeyA, v)
		return v
	})

	caps := New()
	if err := caps.Boot(); err != nil {
		t.Fatalf("Boot 失败：%v", err)
	}
	keys := caps.Provided()
	count := 0
	for _, key := range keys {
		if key == probeKeyA {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("同一能力在提供清单里出现 %d 次（应为 1）：%v", count, keys)
	}
}

func TestMustBuildsDependenciesRecursively(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	order := make([]string, 0, 2)
	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA {
		Must[factoryProbeB](c, probeKeyB)
		order = append(order, "a")
		return probeValue{name: "a"}
	})
	Register[factoryProbeB](probeKeyB, func(c *Caps) factoryProbeB {
		order = append(order, "b")
		return probeValue{name: "b"}
	})

	caps := New()
	Must[factoryProbeA](caps, probeKeyA)

	if strings.Join(order, ",") != "b,a" {
		t.Fatalf("依赖应先于使用者构造，实际顺序 %v", order)
	}
}

func TestMustDetectsCycle(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA {
		Must[factoryProbeB](c, probeKeyB)
		return probeValue{name: "a"}
	})
	Register[factoryProbeB](probeKeyB, func(c *Caps) factoryProbeB {
		Must[factoryProbeA](c, probeKeyA)
		return probeValue{name: "b"}
	})

	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("构造期环依赖应 panic")
		}
		msg, _ := recovered.(string)
		if !strings.Contains(msg, "循环依赖") || !strings.Contains(msg, "test.probe-a") {
			t.Fatalf("panic 应报出循环链路，实际 %q", msg)
		}
	}()
	Must[factoryProbeA](New(), probeKeyA)
}

func TestRegisterRejectsDuplicate(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA { return probeValue{name: "a"} })
	defer func() {
		if recover() == nil {
			t.Fatal("同一能力重复登记应 panic")
		}
	}()
	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA { return probeValue{name: "a2"} })
}

func TestBootBuildsEveryRegisteredCapability(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	built := map[string]bool{}
	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA {
		built["a"] = true
		return probeValue{name: "a"}
	})
	Register[factoryProbeB](probeKeyB, func(c *Caps) factoryProbeB {
		built["b"] = true
		return probeValue{name: "b"}
	})

	caps := New()
	if err := caps.Boot(); err != nil {
		t.Fatalf("Boot 失败：%v", err)
	}
	if !built["a"] || !built["b"] {
		t.Fatalf("Boot 应构造全部已登记能力，实际 %v", built)
	}
}

func TestAliasReusesSameInstance(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	builds := 0
	Register[factoryProbeA](probeKeyA, func(c *Caps) factoryProbeA {
		builds++
		return probeValue{name: "shared"}
	})
	Alias[factoryProbeB](probeKeyB, probeKeyA)

	caps := New()
	a := Must[factoryProbeA](caps, probeKeyA)
	b := Must[factoryProbeB](caps, probeKeyB)
	if a.Name() != b.Name() || builds != 1 {
		t.Fatalf("别名应复用同一实例，实际 name=%q/%q builds=%d", a.Name(), b.Name(), builds)
	}
}
