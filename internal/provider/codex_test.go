package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodexParseFixture(t *testing.T) {
	out := mustRead(t, "codex-appserver.jsonl")
	if !(Codex{}).Done(out) {
		t.Fatal("fixture contains both responses")
	}
	res, err := Codex{}.Parse(out, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 2 {
		t.Fatalf("%+v", res.Windows)
	}
	p, s := res.Windows[0], res.Windows[1]
	if p.Group != "Codex" || p.Label != "5 小时" || p.Kind != "5h" || s.Label != "每周" || s.Kind != "week" || p.Order >= s.Order {
		t.Fatalf("%+v %+v", p, s)
	}
	if p.ResetsAt == nil || p.ResetsAt.Unix() <= 0 || !strings.Contains(p.Hint, "credits") {
		t.Fatalf("%+v", p)
	}
	if res.Account == nil || res.Account.Email != "user@example.com" || res.Account.Plan != "plus" || res.Account.Key == "" {
		t.Fatalf("%+v", res.Account)
	}
}

func codexOut(rate, account string) []byte {
	return []byte(`{"id":0,"result":{}}` + "\n" + `{"id":1,"result":` + rate + `}` + "\n" + `{"id":2,"result":` + account + `}` + "\n")
}

func TestCodexParseApiKeyMode(t *testing.T) {
	_, err := Codex{}.Parse(codexOut(`{"rateLimits":null}`, `{"account":{"type":"apiKey"}}`), time.Now())
	if !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("%v", err)
	}
	_, err = Codex{}.Parse([]byte(`{"id":0,"result":{}}`+"\n"+`{"id":1,"error":{"message":"not logged in"}}`+"\n"+`{"id":2,"result":{"account":null}}`), time.Now())
	if !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("%v", err)
	}
}

func TestCodexParseOddWindowLabel(t *testing.T) {
	rate := `{"rateLimitsByLimitId":{"codex":{"limitId":"codex","primary":{"usedPercent":12.5,"windowDurationMins":120,"resetsAt":1795756955},"secondary":null}}}`
	res, err := Codex{}.Parse(codexOut(rate, `{"account":{"type":"chatgpt","email":"a@b","planType":"pro"}}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 1 || res.Windows[0].Label != "2 小时" || res.Windows[0].Kind != "" || res.Windows[0].UsedPercent != 12.5 {
		t.Fatalf("%+v", res.Windows)
	}
}

func TestCodexMultipleLimitGroups(t *testing.T) {
	rate := `{"rateLimitsByLimitId":{"codex":{"limitId":"codex","primary":{"usedPercent":1,"windowDurationMins":300,"resetsAt":1}},"other":{"limitId":"other","limitName":"Spark","primary":{"usedPercent":2,"windowDurationMins":300,"resetsAt":1}}}}`
	res, err := Codex{}.Parse(codexOut(rate, `{"account":{"type":"chatgpt","email":"a@b"}}`), time.Now())
	if err != nil || len(res.Windows) != 2 || res.Windows[0].Group != "Codex" || res.Windows[1].Group != "Spark" {
		t.Fatalf("%+v %v", res.Windows, err)
	}
}

func TestCodexDone(t *testing.T) {
	if (Codex{}).Done([]byte(`{"id":0,"result":{}}` + "\n" + `{"id":1,"result":{}}` + "\n")) {
		t.Fatal("needs id 2")
	}
	if !(Codex{}).Done([]byte(`{"id":1,"result":{}}` + "\n" + `{"id":2,"error":{}}` + "\n")) {
		t.Fatal("errors count as responses")
	}
	if len((Codex{}).Stdin()) == 0 || !strings.Contains(string((Codex{}).Stdin()), "account/rateLimits/read") {
		t.Fatal("stdin")
	}
}

func TestCodexStdinClientVersion(t *testing.T) {
	old := ClientVersion
	t.Cleanup(func() { ClientVersion = old })
	ClientVersion = "1.2.3"
	first, _, _ := bytes.Cut((Codex{}).Stdin(), []byte("\n"))
	var req struct {
		Params struct {
			ClientInfo map[string]string `json:"clientInfo"`
		} `json:"params"`
	}
	if err := json.Unmarshal(first, &req); err != nil {
		t.Fatal(err)
	}
	if ci := req.Params.ClientInfo; ci["version"] != "1.2.3" || ci["name"] != "quotawatcher" || ci["title"] != "QuotaWatcher" {
		t.Fatalf("clientInfo = %v", ci)
	}
}

func TestCodexCommandEnv(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	def := filepath.Join(home, ".codex")
	os.MkdirAll(def, 0o755)
	args, env := Codex{}.Command(def, []string{"CODEX_HOME=/x", "PATH=/bin"})
	if strings.Join(args, " ") != "app-server" {
		t.Fatalf("%v", args)
	}
	if _, n := envValue(env, "CODEX_HOME"); n != 0 {
		t.Fatalf("%v", env)
	}
	other := filepath.Join(home, "c2")
	os.MkdirAll(other, 0o755)
	_, env = Codex{}.Command(other, []string{"CODEX_HOME=/x"})
	if v, n := envValue(env, "CODEX_HOME"); n != 1 || v != other {
		t.Fatalf("%v", env)
	}
}

func TestCodexValidateDir(t *testing.T) {
	d := t.TempDir()
	if err := (Codex{}).ValidateDir(d); err == nil {
		t.Fatal("empty dir")
	}
	writeJSON(t, filepath.Join(d, "config.toml"), "")
	if err := (Codex{}).ValidateDir(d); err != nil {
		t.Fatal(err)
	}
}

func TestCodexDefaultDirs(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	os.MkdirAll(filepath.Join(home, ".codex"), 0o755)
	extra := filepath.Join(home, "c2")
	os.MkdirAll(extra, 0o755)
	t.Setenv("CODEX_HOME", extra)
	if got := (Codex{}).DefaultDirs(); len(got) != 2 || got[1] != extra {
		t.Fatalf("%v", got)
	}
}

func TestCodexRateErrorWhenLoggedInIsNotLoginError(t *testing.T) {
	out := []byte(`{"id":1,"error":{"message":"backend unavailable"}}` + "\n" + `{"id":2,"result":{"account":{"type":"chatgpt","email":"a@b","planType":"plus"}}}` + "\n")
	_, err := Codex{}.Parse(out, time.Now())
	if err == nil || errors.Is(err, ErrNotLoggedIn) || !strings.Contains(err.Error(), "backend unavailable") {
		t.Fatalf("%v", err)
	}
}
