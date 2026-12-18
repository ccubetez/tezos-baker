package control

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baker/internal/octez"
)

func TestDALFailureAndRetry(t *testing.T) {
	c := readyForBaking(t)
	c.stopAux = nil
	c.s.DAL = "off"
	c.s.DALPeers = 0
	c.s.Report.Ready = false
	c.s.Signer = "unknown"
	c.s.Report.Consensus = c.s.Config.Address
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", rpcPort))
	if err != nil {
		t.Skip(err)
	}
	srv := http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chains/main/blocks/genesis/hash" {
			fmt.Fprintf(w, "%q", octez.Genesis)
			return
		}
		fmt.Fprintf(w, "%q", octez.ChainID)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	path := filepath.Join(filepath.Dir(c.exe), "octez-dal-node")
	setScript := func(script string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	waitFor := func(done func(State) bool) State {
		t.Helper()
		for i := 0; i < 200; i++ {
			if s := c.Read(); done(s) {
				return s
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("не дождались обновления DAL", c.Read().Events)
		return State{}
	}
	setScript("echo 'Configuration loaded successfully'; echo 'DAL node data directory is locked by another process' >&2; exit 123")
	if err := c.Do("dal", ""); err != nil {
		t.Fatal(err)
	}
	s := waitFor(func(s State) bool { return s.DAL == "off" && s.DALFailure != "" })
	if !strings.Contains(s.DALFailure, "занята") || s.ServiceError != s.DALFailure || s.DALInfo != "" || s.DALPort != 0 || s.DALPeers != 0 || s.Events[len(s.Events)-1].Message != s.DALFailure {
		t.Fatalf("сбой не отображается: %+v", s)
	}
	setScript("echo 'generating an identity file'; exec sleep 20")
	if err := c.Do("dal", ""); err != nil {
		t.Fatal(err)
	}
	s = waitFor(func(s State) bool { return strings.Contains(s.DALInfo, "идентификатор") })
	if s.DALPort != 11732 || s.DALFailure != "" || s.ServiceError != "" || s.DAL != "waiting" || s.Baker != "off" {
		t.Fatalf("повтор: %+v", s)
	}
	if err := c.Do("dal", ""); err == nil {
		t.Fatal("двойной запуск")
	}
	if err := c.Do("dalStop", ""); err != nil {
		t.Fatal(err)
	}
	s = waitFor(func(s State) bool { return s.DAL == "off" })
	if s.ServiceError != "" || s.DALFailure != "" || s.DALInfo != "" || s.DALPort != 0 || s.DALPeers != 0 {
		t.Fatal("Ложная ошибка при остановке", s)
	}
}
