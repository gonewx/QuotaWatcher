package provider

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"quotawatcher/internal/model"
)

func TestColabParseFixture(t *testing.T) {
	res, err := Colab{}.Parse(mustRead(t, "colab-usage.txt"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 2 {
		t.Fatalf("windows = %+v", res.Windows)
	}
	b, c := res.Windows[0], res.Windows[1]
	if b.Type != model.TypeBalance || b.Value != 194.61 || b.RatePerHour != 2.33 || b.Unit != "CU" || b.Label != "余额" {
		t.Errorf("balance = %+v", b)
	}
	if c.Type != model.TypeCount || c.Value != 1 || c.Label != "运行时" {
		t.Errorf("count = %+v", c)
	}
	if b.Key == c.Key || b.Group != c.Group {
		t.Errorf("keys/groups: %+v %+v", b, c)
	}
}

func TestColabParseWithBanner(t *testing.T) {
	// 每日更新检查可能在输出前后插入提示行
	out := "A new version of colab-cli is available (0.9.0).\nCurrent balance: 0.00 compute units\nUsage rate: 0.00/hr\nActive assignments: 0\n"
	res, err := Colab{}.Parse([]byte(out), time.Now())
	if err != nil || len(res.Windows) != 2 || res.Windows[0].Value != 0 || res.Windows[0].RatePerHour != 0 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

func TestColabParseUnknownOutput(t *testing.T) {
	res, err := Colab{}.Parse([]byte("something unexpected"), time.Now())
	if err != nil || len(res.Windows) != 0 || res.RawFallback != "something unexpected" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

func TestColabLoginRequired(t *testing.T) {
	if !(Colab{}).LoginRequired([]byte("\nTo authorize colab-cli, visit this URL in any browser:\n")) {
		t.Error("应识别登录提示")
	}
	if (Colab{}).LoginRequired([]byte("[colab] Warning: failed to fetch compute-unit info: boom")) {
		t.Error("普通错误不是登录提示")
	}
}

func TestColabDirs(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	if d := (Colab{}).DefaultDirs(); d != nil {
		t.Errorf("无目录时 DefaultDirs = %v", d)
	}
	dir := filepath.Join(home, ".config", "colab-cli")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if d := (Colab{}).DefaultDirs(); len(d) != 1 || d[0] != dir {
		t.Errorf("DefaultDirs = %v", d)
	}
	if err := (Colab{}).ValidateDir(dir); err != nil {
		t.Error(err)
	}
	if err := (Colab{}).ValidateDir(t.TempDir()); err == nil {
		t.Error("非默认目录应被拒绝")
	}
	args, _ := Colab{}.Command(dir, nil)
	if len(args) != 1 || args[0] != "usage" {
		t.Errorf("args = %v", args)
	}
}
