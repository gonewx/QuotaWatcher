package cache

import (
	"errors"
	"testing"
	"time"

	"quotawatcher/internal/model"
	"quotawatcher/internal/runner"
)

func TestCacheFailureKeepsWindows(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	e := ApplySuccess(Entry{InstanceID: "i"}, model.Account{Key: "k"}, model.ParseResult{Windows: []model.QuotaWindow{{Key: "w"}}}, t0)
	e = ApplyFailure(e, &runner.Error{Kind: runner.KindTimeout, Msg: "超时"}, t0.Add(time.Minute))
	if len(e.Windows) != 1 || !e.FetchedAt.Equal(t0) || e.LastError.Kind != runner.KindTimeout || !e.LastErrorAt.Equal(t0.Add(time.Minute)) || e.Account.Key != "k" {
		t.Fatalf("%+v", e)
	}
}

func TestCacheSuccessClearsError(t *testing.T) {
	t0 := time.Now()
	e := ApplyFailure(Entry{}, &runner.Error{Kind: runner.KindExit, Msg: "x"}, t0)
	e = ApplySuccess(e, model.Account{}, model.ParseResult{RawFallback: "raw"}, t0.Add(time.Second))
	if e.LastError != nil || e.LastErrorAt != nil || e.RawFallback != "raw" || e.FetchedAt == nil {
		t.Fatalf("%+v", e)
	}
}

func TestCacheSuccessReplacesWindows(t *testing.T) {
	t0 := time.Now()
	e := ApplySuccess(Entry{}, model.Account{}, model.ParseResult{Windows: []model.QuotaWindow{{Key: "a"}, {Key: "b"}}}, t0)
	e = ApplySuccess(e, model.Account{}, model.ParseResult{Windows: []model.QuotaWindow{{Key: "a"}}}, t0)
	if len(e.Windows) != 1 {
		t.Fatalf("%+v", e.Windows)
	}
}

func TestCacheRoundTrip(t *testing.T) {
	d := t.TempDir()
	t.Setenv("HOME", d) // macOS 的数据目录由 HOME 推出
	t.Setenv("XDG_DATA_HOME", d)
	t.Setenv("LOCALAPPDATA", d)
	if e, err := Load("nope"); err != nil || e.FetchedAt != nil {
		t.Fatalf("%+v %v", e, err)
	}
	reset := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	e := ApplySuccess(Entry{InstanceID: "x"}, model.Account{Key: "k", Email: "e"}, model.ParseResult{Windows: []model.QuotaWindow{{Key: "w", UsedPercent: 12.5, ResetsAt: &reset}}}, reset)
	e = ApplyFailure(e, &runner.Error{Kind: runner.KindExit, Msg: "m"}, reset)
	if err := Save(e); err != nil {
		t.Fatal(err)
	}
	got, err := Load("x")
	if err != nil || got.Account.Email != "e" || got.Windows[0].UsedPercent != 12.5 || !got.Windows[0].ResetsAt.Equal(reset) || got.LastError.Msg != "m" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPickAccountKeepsPreviousOnReadError(t *testing.T) {
	prev := model.Account{Key: "k", Email: "e"}
	if got := PickAccount(prev, model.Account{}, errors.New("half-written file")); got != prev {
		t.Fatalf("%+v", got)
	}
	next := model.Account{Key: "n"}
	if got := PickAccount(prev, next, nil); got != next {
		t.Fatalf("%+v", got)
	}
}
