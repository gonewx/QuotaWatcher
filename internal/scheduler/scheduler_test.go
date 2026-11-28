package scheduler

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"quotawatcher/internal/model"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type counter struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *counter) fetch(_ context.Context, inst model.Instance) {
	c.mu.Lock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[inst.ID]++
	c.mu.Unlock()
}
func (c *counter) get(id string) int { c.mu.Lock(); defer c.mu.Unlock(); return c.n[id] }

func insts(ids ...string) ([]model.Instance, map[string]time.Duration) {
	var out []model.Instance
	iv := map[string]time.Duration{}
	for _, id := range ids {
		out = append(out, model.Instance{ID: id})
		iv[id] = 10 * time.Minute
	}
	return out, iv
}

func newSched(f Fetcher, conc int) (*Scheduler, *clock) {
	c := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return New(f, conc, c.now), c
}

func TestStartRefreshesAllOnce(t *testing.T) {
	var cnt counter
	s, _ := newSched(cnt.fetch, 2)
	list, iv := insts("a", "b", "c")
	list[2].Disabled = true
	s.SetInstances(list, iv)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	s.Wait()
	if cnt.get("a") != 1 || cnt.get("b") != 1 || cnt.get("c") != 0 {
		t.Fatalf("%v", cnt.n)
	}
}

func TestIntervalDue(t *testing.T) {
	var cnt counter
	s, c := newSched(cnt.fetch, 2)
	s.SetInstances(insts("a"))
	s.RefreshNow()
	s.Wait()
	c.add(9 * time.Minute)
	s.tick()
	s.Wait()
	if cnt.get("a") != 1 {
		t.Fatal("refreshed too early")
	}
	c.add(time.Minute)
	s.tick()
	s.Wait()
	if cnt.get("a") != 2 {
		t.Fatal("not refreshed when due")
	}
}

func TestManualOnlyNeverAuto(t *testing.T) {
	var cnt counter
	s, c := newSched(cnt.fetch, 2)
	list, iv := insts("a")
	iv["a"] = 0
	s.SetInstances(list, iv)
	s.RefreshNow("a")
	s.Wait()
	c.add(48 * time.Hour)
	s.tick()
	s.Wait()
	if cnt.get("a") != 1 {
		t.Fatalf("%d", cnt.get("a"))
	}
}

func TestDisabledSkipped(t *testing.T) {
	var cnt counter
	s, c := newSched(cnt.fetch, 2)
	list, iv := insts("a")
	list[0].Disabled = true
	s.SetInstances(list, iv)
	s.RefreshNow("a")
	c.add(time.Hour)
	s.tick()
	s.Wait()
	if cnt.get("a") != 0 {
		t.Fatal("disabled refreshed")
	}
}

func TestNoDuplicateConcurrentRefresh(t *testing.T) {
	release := make(chan struct{})
	var n atomic.Int32
	s, _ := newSched(func(context.Context, model.Instance) { n.Add(1); <-release }, 2)
	s.SetInstances(insts("a"))
	s.RefreshNow("a")
	s.RefreshNow("a")
	time.Sleep(20 * time.Millisecond)
	if !s.Running()["a"] {
		t.Fatal("should be running")
	}
	close(release)
	s.Wait()
	if n.Load() != 1 || s.Running()["a"] {
		t.Fatalf("ran %d times", n.Load())
	}
}

func TestConcurrencyLimit(t *testing.T) {
	var active, peak atomic.Int32
	s, _ := newSched(func(context.Context, model.Instance) {
		v := active.Add(1)
		for {
			p := peak.Load()
			if v <= p || peak.CompareAndSwap(p, v) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		active.Add(-1)
	}, 2)
	s.SetInstances(insts("a", "b", "c", "d", "e"))
	s.RefreshNow()
	s.Wait()
	if peak.Load() != 2 {
		t.Fatalf("peak %d", peak.Load())
	}
}

func TestSchedulerTimeoutDoesNotBlockOthers(t *testing.T) {
	var cnt counter
	s, _ := newSched(func(ctx context.Context, inst model.Instance) {
		if inst.ID == "slow" {
			<-ctx.Done()
			return
		}
		cnt.fetch(ctx, inst)
	}, 1)
	s.Timeout = 100 * time.Millisecond
	s.SetInstances(insts("slow", "b", "c"))
	start := time.Now()
	s.RefreshNow()
	s.Wait()
	if cnt.get("b") != 1 || cnt.get("c") != 1 || time.Since(start) > time.Second {
		t.Fatalf("%v %v", cnt.n, time.Since(start))
	}
}

func TestFailureNoFastRetry(t *testing.T) {
	var cnt counter
	s, c := newSched(cnt.fetch, 2) // Fetcher 无论成败都返回，调度器只看尝试时间
	s.SetInstances(insts("a"))
	s.RefreshNow()
	s.Wait()
	for i := 0; i < 5; i++ {
		c.add(time.Minute)
		s.tick()
	}
	s.Wait()
	if cnt.get("a") != 1 {
		t.Fatalf("%d", cnt.get("a"))
	}
}

func TestOnChangeCalled(t *testing.T) {
	var calls atomic.Int32
	s, _ := newSched(func(context.Context, model.Instance) {}, 2)
	s.OnChange(func() { calls.Add(1) })
	s.SetInstances(insts("a"))
	s.RefreshNow()
	s.Wait()
	if calls.Load() < 2 { // 开始 + 结束
		t.Fatalf("%d", calls.Load())
	}
}

func TestPausedSkipsTickButAllowsManual(t *testing.T) {
	var cnt counter
	s, c := newSched(cnt.fetch, 2)
	s.SetInstances(insts("a", "b"))
	s.RefreshNow()
	s.Wait()
	s.SetPaused("a", true)
	s.SetInstances(insts("a", "b")) // 暂停跨实例列表更新保留
	c.add(11 * time.Minute)
	s.tick()
	s.Wait()
	if cnt.get("a") != 1 || cnt.get("b") != 2 {
		t.Fatalf("tick: %v", cnt.n)
	}
	s.RefreshNow("a")
	s.Wait()
	if cnt.get("a") != 2 || !s.Paused("a") {
		t.Fatalf("manual: %v", cnt.n)
	}
	s.SetPaused("a", false)
	c.add(11 * time.Minute)
	s.tick()
	s.Wait()
	if cnt.get("a") != 3 {
		t.Fatalf("resumed: %v", cnt.n)
	}
}
