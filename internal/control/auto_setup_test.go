package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/install"
	"baker/internal/octez"
)

func setupServices(bin string) error {
	for _, name := range []string{"octez-dal-node", "octez-client", "octez-baker", "octez-accuser", "octez-signer"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
			return err
		}
	}
	return nil
}

func setupController(t *testing.T) *Controller {
	t.Helper()
	c := testController(t)
	if err := c.Do("wizard", "new"); err != nil {
		t.Fatal(err)
	}
	c.requirements = func(bool) install.Requirements { return install.Requirements{} }
	c.planSnapshot = func(context.Context) (install.Plan, error) {
		return install.Plan{}, errors.New("unexpected snapshot request")
	}
	if err := setupServices(filepath.Join(c.home, "bin")); err != nil {
		t.Fatal(err)
	}
	return c
}

func requestSetup(t *testing.T, c *Controller, mode string) *Offer {
	t.Helper()
	if err := c.Do("planSetup", mode); err != nil {
		t.Fatal(err)
	}
	s := waitPhase(t, c, "idle")
	if s.Task != "" || s.Problem != "" || s.Offer == nil || s.Offer.Kind != "planSetup" || s.Offer.Approval == "" {
		t.Fatalf("no plan offered: %s %+v", s.Problem, s.Offer)
	}
	return s.Offer
}

func TestAutoSetupExistingStore(t *testing.T) {
	c := setupController(t)
	if err := os.MkdirAll(filepath.Join(nodeDir(c.s.Config), "store"), 0700); err != nil {
		t.Fatal(err)
	}
	dir := nodeDir(c.s.Config)
	cfg, err := json.Marshal(map[string]string{"network": "shadownet", "data-dir": dir})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "config.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	if c.Do("planSetup", "genesis") == nil {
		t.Fatal("genesis offered on existing store")
	}
	o := requestSetup(t, c, "")
	if o.Size != 0 || len(o.Items) != 0 || c.Do("confirmSetup", o.Approval) == nil {
		t.Fatal("missing consent")
	}
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"start", "confirm", "planSetup", "planSnapshot", "wizard", "confirmSetup"} {
		if c.Do(cmd, "planSetup") == nil {
			t.Errorf("accepted conflicting %q", cmd)
		}
	}
	if err := c.Do("cancelOffer", ""); err != nil {
		t.Fatal(err)
	}
	next := requestSetup(t, c, "")
	if next.Approval == o.Approval || c.Do("confirmSetup", o.Approval) == nil {
		t.Fatal("stale confirmation")
	}
	if !freePort(rpcPort) || c.s.Machine.Disk < reserve {
		t.Skip("node port or disk unavailable")
	}
	if err := c.Do("confirmSetup", next.Approval); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, c, "sync")
	if st.Task != "node" || !st.Config.Resume || st.DAL != "off" || st.Baker != "off" || st.ManagedSigner != "off" || st.Offer != nil {
		t.Fatal("unexpected services or missing node")
	}
	if err := c.Do("stop", ""); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, c, "idle")
	if c.Do("confirmSetup", next.Approval) == nil {
		t.Fatal("approval reused")
	}
}

func TestAutoSetupScopeAndStaleProfile(t *testing.T) {
	c := setupController(t)
	c.s.Config.Wizard = "dashboard"
	if c.Do("planSetup", "") == nil {
		t.Fatal("outside setup wizard")
	}
	c.s.Config.Wizard = "new"
	c.s.Config.WatchOnly = true
	if c.Do("planSetup", "") == nil {
		t.Fatal("watch-only")
	}
	c.s.Config.WatchOnly = false
	c.s.NetworkID = "mainnet"
	if c.Do("planSetup", "") == nil {
		t.Fatal("wrong network")
	}
	c.s.NetworkID = octez.ChainID
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	c.planSnapshot = func(context.Context) (install.Plan, error) { return install.Plan{Size: 5, Hash: octez.Genesis}, nil }
	o := requestSetup(t, c, "")
	if err := os.MkdirAll(filepath.Join(nodeDir(c.s.Config), "context"), 0700); err != nil {
		t.Fatal(err)
	}
	if c.Do("confirmSetup", o.Approval) == nil {
		t.Fatal("database created since offer")
	}
}

func TestAutoSetupSnapshotFailureAndHomebrew(t *testing.T) {
	c := setupController(t)
	if err := c.Do("planSetup", ""); err != nil {
		t.Fatal(err)
	}
	s := waitPhase(t, c, "idle")
	if s.Offer != nil || !strings.Contains(s.Problem, "снимок") {
		t.Fatal("silently skipped invalid snapshot")
	}
	var installed atomic.Bool
	c.requirements = func(bool) install.Requirements {
		if installed.Load() {
			return install.Requirements{}
		}
		return install.Requirements{Brew: true, Missing: []string{"hidapi"}}
	}
	c.installLibraries = func(_ context.Context, services bool, approved []string) error {
		if !services || !slices.Equal(approved, []string{"hidapi"}) {
			return errors.New("wrong dependencies")
		}
		installed.Store(true)
		return nil
	}
	o := requestSetup(t, c, "genesis")
	if o.Libraries == nil || !o.SkipSnapshot || c.Do("confirmSetup", o.Approval) == nil || c.Do("installLibraries", "") == nil || installed.Load() {
		t.Fatal("separate library consent missing")
	}
	if err := c.Do("installLibraries", o.Approval); err != nil {
		t.Fatal(err)
	}
	s = waitPhase(t, c, "idle")
	if s.Offer == nil || !s.Offer.SkipSnapshot || s.Offer.Libraries != nil || s.Offer.Approval == o.Approval || !installed.Load() || s.Offer.Size != 0 {
		t.Fatalf("missing second approval: %s %+v", s.Problem, s.Offer)
	}
}

func TestAutoSetupCancel(t *testing.T) {
	for _, stage := range []string{"planning", "download"} {
		t.Run(stage, func(t *testing.T) {
			c := setupController(t)
			if err := c.Do("policy", "off"); err != nil {
				t.Fatal(err)
			}
			c.planSnapshot = func(ctx context.Context) (install.Plan, error) {
				if stage == "planning" {
					<-ctx.Done()
					return install.Plan{}, ctx.Err()
				}
				return install.Plan{Size: 5, Hash: octez.Genesis}, nil
			}
			c.fetchSnapshot = func(ctx context.Context, _ install.Plan, _ string, _ func(int64)) error {
				<-ctx.Done()
				return ctx.Err()
			}
			if stage == "planning" {
				if err := c.Do("planSetup", ""); err != nil {
					t.Fatal(err)
				}
			} else {
				if c.s.Machine.Disk < reserve+15 {
					t.Skip("disk unavailable")
				}
				o := requestSetup(t, c, "")
				if err := c.Do("confirmSetup", o.Approval); err != nil {
					t.Fatal(err)
				}
			}
			waitPhase(t, c, stage)
			if err := c.Do("stop", ""); err != nil {
				t.Fatal(err)
			}
			s := waitPhase(t, c, "idle")
			if s.Task != "" || s.Problem != "" || s.Offer != nil || s.Config.Resume || !s.Fresh {
				t.Fatal("incomplete cancellation")
			}
			requestSetup(t, c, "genesis")
		})
	}
}

func TestAutoSetupFullPipeline(t *testing.T) {
	c := setupController(t)
	if !freePort(rpcPort) {
		t.Skip("port unavailable")
	}
	if _, err := install.PlanNode(t.Context()); err != nil {
		t.Skip(err)
	}
	if _, err := install.PlanServices(t.Context()); err != nil {
		t.Skip(err)
	}
	if err := os.RemoveAll(filepath.Join(c.home, "bin")); err != nil {
		t.Fatal(err)
	}
	c.exe = ""
	if err := c.Do("policy", "off"); err != nil {
		t.Fatal(err)
	}
	snapshot := install.Plan{Title: "test snapshot", Hash: octez.Genesis, Size: 5}
	c.planSnapshot = func(context.Context) (install.Plan, error) { return snapshot, nil }
	var steps []string
	c.installNode = func(_ context.Context, p install.Plan, bin string, _ func(int64)) error {
		steps = append(steps, "planNode")
		if err := os.Mkdir(bin, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(bin, "octez-node"), []byte(`#!/bin/sh
set -eu
case "$1" in
--version) echo 'test (Octez `+install.OctezVersion+`)' ;;
config) printf '{"network":"shadownet","data-dir":"%s"}' "$PWD" >config.json ;;
snapshot) test "$2" = import; test -s "$3"; test "$4" = --block; mkdir store context ;;
*) exit 12 ;;
esac
`), 0700)
	}
	c.installServices = func(_ context.Context, p install.Plan, bin string, _ func(int64)) error {
		steps = append(steps, "planServices")
		return setupServices(bin)
	}
	var failSnapshot = true
	c.fetchSnapshot = func(_ context.Context, p install.Plan, file string, _ func(int64)) error {
		if p != snapshot {
			return errors.New("snapshot changed")
		}
		if failSnapshot {
			failSnapshot = false
			return errors.New("snapshot unavailable")
		}
		steps = append(steps, "planSnapshot")
		return os.WriteFile(file, []byte("local"), 0600)
	}
	started := make(chan string, 1)
	c.run = func(ctx context.Context, exe, dir string, port int, log func(string)) error {
		started <- dir
		<-ctx.Done()
		return nil
	}
	o := requestSetup(t, c, "")
	var kinds []string
	var total int64
	for _, item := range o.Items {
		kinds = append(kinds, item.Kind)
		total += item.Size
	}
	if !slices.Equal(kinds, []string{"planNode", "planServices", "planSnapshot"}) || o.Size != total || o.Items[2].Hash != snapshot.Hash || len(steps) != 0 {
		t.Fatal("incorrect offer")
	}
	if c.s.Machine.Disk < reserve+3*total {
		t.Skip("disk unavailable")
	}
	if err := c.Do("confirmSetup", o.Approval); err != nil {
		t.Fatal(err)
	}
	failed := waitPhase(t, c, "idle")
	if failed.Problem != "snapshot unavailable" || !failed.Fresh || failed.Config.Resume || failed.Offer != nil || len(steps) != 2 {
		t.Fatalf("unexpected recovery after snapshot failure: %s", failed.Problem)
	}
	retry := requestSetup(t, c, "")
	if len(retry.Items) != 1 || retry.Items[0].Kind != "planSnapshot" || retry.Size != snapshot.Size {
		t.Fatal("installer attempted to download installed components again")
	}
	if err := c.Do("confirmSetup", retry.Approval); err != nil {
		t.Fatal(err)
	}
	select {
	case dir := <-started:
		s := c.Read()
		if dir != nodeDir(s.Config) || s.Fresh || !s.LocalNode || !s.LocalServices || !slices.Equal(kinds, steps) || s.Task != "node" || s.Baker != "off" {
			t.Fatal("invalid setup sequence")
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("node did not start: %s", c.Read().Problem)
	}
}
