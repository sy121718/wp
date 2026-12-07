package config

import (
	"testing"

	"go_wp/pkg/database"
	"go_wp/pkg/queue"
)

func boolPtr(v bool) *bool { return &v }

func TestRunMigrationsEnabledDefaultsTrue(t *testing.T) {
	forceMigrationsSet(false)
	disableMigrations.Store(false)
	defer func() {
		forceMigrationsSet(false)
		disableMigrations.Store(false)
	}()

	cases := []struct {
		name string
		cfg  *Config
	}{
		{"nil 配置", nil},
		{"键缺失", &Config{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !runMigrationsEnabled(tc.cfg) {
				t.Fatal("未显式配置时应视为 true（保持既有行为）")
			}
		})
	}
}

func TestRunMigrationsEnabledExplicitValues(t *testing.T) {
	forceMigrationsSet(false)
	disableMigrations.Store(false)
	defer func() {
		forceMigrationsSet(false)
		disableMigrations.Store(false)
	}()

	on := &Config{Database: database.Config{RunMigrations: boolPtr(true)}}
	if !runMigrationsEnabled(on) {
		t.Fatal("显式 true 应执行迁移")
	}

	off := &Config{Database: database.Config{RunMigrations: boolPtr(false)}}
	if runMigrationsEnabled(off) {
		t.Fatal("显式 false 应跳过迁移")
	}
}

func TestForceMigrationsOverridesConfig(t *testing.T) {
	forceMigrationsSet(false)
	disableMigrations.Store(false)
	defer func() {
		forceMigrationsSet(false)
		disableMigrations.Store(false)
	}()

	off := &Config{Database: database.Config{RunMigrations: boolPtr(false)}}
	if runMigrationsEnabled(off) {
		t.Fatal("前置条件不成立：未强制时应跳过")
	}

	ForceMigrations()
	if !runMigrationsEnabled(off) {
		t.Fatal("ForceMigrations 之后必须强制执行迁移与 seed")
	}
}

func TestSuppressWorkersUsesComponentConfig(t *testing.T) {
	originalSnap := snapshot.Load()
	originalComponents := runtimeComponents
	originalSuppression := suppressWorkers.Load()
	t.Cleanup(func() {
		_ = CloseComponents()
		snapshot.Store(originalSnap)
		runtimeComponents = originalComponents
		suppressWorkers.Store(originalSuppression)
	})
	for _, migration := range []bool{false, true} {
		cfg := &Config{
			Queue: queue.Config{RunWorker: true},
		}
		snapshot.Store(cfg)
		suppressWorkers.Store(false)
		if migration {
			SuppressWorkers()
		}
		called := false
		runtimeComponents = []runtimeComponent{{Name: "queue-policy-probe", Init: func(componentConfig *Config) error {
			called = true
			effectiveRunWorker := componentConfig.Queue.RunWorker && !suppressWorkers.Load()
			if componentConfig != cfg || effectiveRunWorker != !migration {
				t.Fatalf("迁移=%v 时实际组件消费者策略不正确", migration)
			}
			return nil
		}}}
		if err := InitComponents(); err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("未走真实组件初始化入口")
		}
		if err := CloseComponents(); err != nil {
			t.Fatal(err)
		}
	}
}
