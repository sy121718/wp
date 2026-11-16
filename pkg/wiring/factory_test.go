package wiring

import (
	"strings"
	"testing"
)

type demoStore interface{ Name() string }

type demoRepo interface {
	Name() string
	Repo() string
}

type demoBilling interface {
	Name() string
	Charge() string
}

type storeImpl struct{ n string }

func (s *storeImpl) Name() string { return s.n }

type repoImpl struct{ storeImpl }

func (r *repoImpl) Repo() string { return "repo" }

type otherStore struct{}

func (o *otherStore) Name() string { return "other" }

type billingImpl struct{ storeImpl }

func (b *billingImpl) Charge() string { return "charged" }

func freshCaps(t *testing.T) *Caps {
	t.Helper()
	// 上一个用例结束时清空登记表，所以这里直接开新容器即可。
	t.Cleanup(ResetRegistry)
	return New()
}

func TestMustBuildsOnDemand(t *testing.T) {
	built := 0
	Register(func(c *Caps) demoStore {
		built++
		return &storeImpl{n: "s"}
	})
	c := freshCaps(t)
	if got := Must[demoStore](c).Name(); got != "s" {
		t.Fatalf("Name() = %q", got)
	}
	if built != 1 {
		t.Fatalf("构造次数 = %d，期望 1（第二次取用应复用实例）", built)
	}
	_ = Must[demoStore](c)
	if built != 1 {
		t.Fatalf("构造次数 = %d，期望 1", built)
	}
}

func TestMustBuildsDependenciesRecursively(t *testing.T) {
	Register(func(c *Caps) demoRepo { return &repoImpl{storeImpl{n: "r"}} })
	Register(func(c *Caps) demoBilling {
		// 构造函数内部继续取依赖，容器递归展开。
		if Must[demoRepo](c).Repo() != "repo" {
			panic("依赖没构造")
		}
		return &billingImpl{}
	})
	c := freshCaps(t)
	if got := Must[demoBilling](c).Charge(); got != "charged" {
		t.Fatalf("Charge() = %q", got)
	}
}

func TestMustDetectsCycle(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "循环依赖") {
			t.Fatalf("panic = %v，期望循环依赖", r)
		}
	}()
	Register(func(c *Caps) demoRepo { Must[demoBilling](c); return &repoImpl{} })
	Register(func(c *Caps) demoBilling { Must[demoRepo](c); return &billingImpl{} })
	c := freshCaps(t)
	Must[demoRepo](c)
}

func TestRegisterRejectsDuplicate(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "重复登记") {
			t.Fatalf("panic = %v，期望重复登记", r)
		}
	}()
	_ = freshCaps(t) // 注册用例自身的清理，避免登记表漏到下一个用例
	Register(func(c *Caps) demoStore { return &storeImpl{} })
	Register(func(c *Caps) demoStore { return &storeImpl{} })
}

func TestBootBuildsEveryRegisteredCapability(t *testing.T) {
	var built []string
	Register(func(c *Caps) demoStore { built = append(built, "store"); return &storeImpl{} })
	Register(func(c *Caps) demoRepo { built = append(built, "repo"); return &repoImpl{} })
	c := freshCaps(t)
	if err := c.Boot(); err != nil {
		t.Fatalf("Boot() = %v", err)
	}
	if len(built) != 2 {
		t.Fatalf("构造了 %v，期望两项都构造", built)
	}
}

func TestBootReportsNilFactory(t *testing.T) {
	Register(func(c *Caps) demoStore { return nil })
	c := freshCaps(t)
	err := c.Boot()
	if err == nil || !strings.Contains(err.Error(), "构造函数返回 nil") {
		t.Fatalf("Boot() = %v，期望报构造失败", err)
	}
}

func TestProvideKeepsModuleInstance(t *testing.T) {
	instance := &storeImpl{n: "provided"}
	Register(func(c *Caps) demoStore {
		// 装配入口末尾自己 Provide 的路径：容器不应再记一次。
		Provide[demoStore](c, instance)
		return instance
	})
	c := freshCaps(t)
	if Must[demoStore](c) != instance {
		t.Fatal("应取到模块自己交出的实例")
	}
	if n := len(c.Provided()); n != 1 {
		t.Fatalf("已提供能力 = %v，期望只有一项", c.Provided())
	}
}

func TestNarrowInterfaceResolvesToWiderProvider(t *testing.T) {
	Register(func(c *Caps) demoRepo { return &repoImpl{} })
	c := freshCaps(t)
	// demoStore 是 demoRepo 的子集接口：同一个实例应当被取到。
	if got := Must[demoStore](c).Name(); got != "" {
		t.Fatalf("Name() = %q", got)
	}
}

func TestConcreteValueResolvesInterface(t *testing.T) {
	c := freshCaps(t)
	// 模块交出具体实现（指针），消费方按接口取用：不必登记别名。
	Provide(c, &repoImpl{storeImpl{n: "concrete"}})
	if got := Must[demoStore](c).Name(); got != "concrete" {
		t.Fatalf("Name() = %q", got)
	}
}

func TestNamedDisambiguatesSameType(t *testing.T) {
	RegisterNamed[demoRepo]("a", func(c *Caps) demoRepo { return &repoImpl{storeImpl{n: "a"}} })
	RegisterNamed[demoRepo]("b", func(c *Caps) demoRepo { return &repoImpl{storeImpl{n: "b"}} })
	c := freshCaps(t)
	if got := MustNamed[demoRepo](c, "a").Name(); got != "a" {
		t.Fatalf("Named(a).Name() = %q", got)
	}
	if got := MustNamed[demoRepo](c, "b").Name(); got != "b" {
		t.Fatalf("Named(b).Name() = %q", got)
	}
}

func TestAmbiguousProvidersPanic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "歧义") {
			t.Fatalf("panic = %v，期望歧义", r)
		}
	}()
	c := freshCaps(t)
	// 两个不同的具体类型都实现了 demoStore：谁都没被指定，必须报歧义而不是随便挑一个。
	Provide[*storeImpl](c, &storeImpl{n: "1"})
	Provide[*otherStore](c, &otherStore{})
	Must[demoStore](c)
}

func TestRequireReportsMissingAndOptDegrades(t *testing.T) {
	c := freshCaps(t)
	Require[demoStore](c, "示例必需能力", func(demoStore) error { return nil })
	Opt[demoRepo](c, "示例可选能力", func(demoRepo) error { return nil })
	err := c.Resolve()
	if err == nil || !strings.Contains(err.Error(), "示例必需能力") {
		t.Fatalf("Resolve() = %v，期望报必需缺失", err)
	}
	if len(c.Degraded()) != 1 || !strings.Contains(c.Degraded()[0], "示例可选能力") {
		t.Fatalf("Degraded() = %v", c.Degraded())
	}
}

func TestResolveInjectsProvidedCapability(t *testing.T) {
	c := freshCaps(t)
	Provide[demoStore](c, &storeImpl{n: "x"})
	var got string
	Require[demoStore](c, "示例", func(s demoStore) error { got = s.Name(); return nil })
	if err := c.Resolve(); err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if got != "x" {
		t.Fatalf("注入值 = %q", got)
	}
}
