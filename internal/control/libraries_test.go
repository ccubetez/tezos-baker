package control

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"

	"baker/internal/install"
)

func TestHomebrewRequiresConsent(t *testing.T) {
	c := testController(t)
	c.s.Version = install.OctezVersion
	var allowed atomic.Bool
	c.requirements = func(services bool) install.Requirements {
		return install.Requirements{Brew: allowed.Load(), Missing: []string{"gmp", "libev", "hidapi"}}
	}
	var count atomic.Int32
	c.installLibraries = func(context.Context, bool, []string) error { count.Add(1); return errors.New("unexpected invocation") }
	request := func() string {
		t.Helper()
		if err := c.Do("planServices", ""); err != nil {
			t.Fatal(err)
		}
		st := waitPhase(t, c, "idle")
		if st.Offer == nil || st.Offer.Libraries == nil || len(st.Offer.Libraries.Missing) != 3 || st.Offer.Approval == "" {
			t.Fatal("нет предложения")
		}
		return st.Offer.Approval
	}
	a := request()
	if c.Do("installLibraries", a) == nil {
		t.Fatal("запуск без Homebrew")
	}
	allowed.Store(true)
	b := request()
	if a == b || c.Do("installLibraries", a) == nil || c.Do("confirm", "planServices") == nil || c.Do("installLibraries", "gmp") == nil {
		t.Fatal("пропущено подтверждение")
	}
	if c.Do("cancelOffer", "") != nil || c.Do("installLibraries", b) == nil || count.Load() != 0 {
		t.Fatal("план не отменён")
	}
}
func TestHomebrewCancellation(t *testing.T) {
	c := testController(t)
	c.s.Version = install.OctezVersion
	c.requirements = func(bool) install.Requirements { return install.Requirements{Brew: true, Missing: []string{"hidapi"}} }
	called := make(chan bool, 1)
	c.installLibraries = func(ctx context.Context, services bool, approved []string) error {
		called <- services && slices.Equal(approved, []string{"hidapi"})
		<-ctx.Done()
		return ctx.Err()
	}
	if err := c.Do("planServices", ""); err != nil {
		t.Fatal(err)
	}
	o := waitPhase(t, c, "idle").Offer
	if err := c.Do("installLibraries", o.Approval); err != nil {
		t.Fatal(err)
	}
	if !<-called || c.Read().Task != "libraries" {
		t.Fatal("несогласованный список")
	}
	if c.Do("start", "") == nil || c.Do("installLibraries", o.Approval) == nil {
		t.Fatal("повторная установка")
	}
	if err := c.Do("stop", ""); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "idle")
	if st.Offer != nil || st.Task != "" || st.Problem != "" {
		t.Fatal("ошибка отмены")
	}
}
func TestHomebrewReturnsToOctezOffer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("интеграция с планом Linux")
	}
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("нужен GPG для плана Linux")
	}
	c := testController(t)
	c.s.Version = install.OctezVersion
	c.exe = ""
	var installed atomic.Bool
	c.requirements = func(bool) install.Requirements {
		if installed.Load() {
			return install.Requirements{Brew: true}
		}
		return install.Requirements{Brew: true, Missing: []string{"gmp", "zstd"}}
	}
	c.installLibraries = func(ctx context.Context, services bool, approved []string) error {
		if services || !slices.Equal(approved, []string{"gmp", "zstd"}) {
			return errors.New("неверный план")
		}
		installed.Store(true)
		return nil
	}
	if err := c.Do("planNode", ""); err != nil {
		t.Fatal(err)
	}
	o := waitPhase(t, c, "idle").Offer
	if err := c.Do("installLibraries", o.Approval); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "idle")
	if st.Offer == nil || st.Offer.Kind != "planNode" || st.Offer.Libraries != nil || st.Offer.Size == 0 || st.Task != "" || c.Do("installLibraries", o.Approval) == nil {
		t.Fatal("план загрузки Octez не показан отдельно")
	}
}
