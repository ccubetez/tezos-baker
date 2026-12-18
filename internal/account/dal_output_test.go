package account

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baker/internal/octez"
)

// Фрагмент stderr Octez 26.0 при занятом порте.
const conflict = "An error occured while initializing P2P server on this address: 0.0.0.0:11732.\n    Reason: Address in use.\n    Please choose another P2P port using --net-addr."

func newDALFixture(t *testing.T, script string) (string, string, int, int) {
	t.Helper()
	l1 := loopback(t, testNetwork)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	rpc := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	root := t.TempDir()
	exe := filepath.Join(root, "octez-dal-node")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return exe, filepath.Join(root, "Application Support", "Тест", "dal"), l1, rpc
}

func TestDALPortFallback(t *testing.T) {
	exe, dir, l1, rpc := newDALFixture(t, `printf '%s\n' "$*" >>calls
test "$2" = "--data-dir" && test "$3" = "." || exit 99
if [ ! -e first ]; then
  touch first
  echo '`+conflict+`' >&2
  exit 123
fi
echo 'The DAL node is ready'
exit 7`)
	var events []DALProgress
	err := RunDAL(t.Context(), exe, dir, testAddr, l1, rpc, func(p DALProgress) { events = append(events, p) })
	if err == nil || !strings.Contains(err.Error(), "код 7") || !strings.Contains(err.Error(), "служба запущена") {
		t.Fatal(err)
	}
	calls, e := os.ReadFile(filepath.Join(dir, "calls"))
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if e != nil || len(lines) != 2 {
		t.Fatal(e, string(calls))
	}
	for i, port := range []int{11732, 11734} {
		for _, arg := range []string{"--data-dir .", "--attester-profiles=" + testAddr, fmt.Sprintf("--rpc-addr=127.0.0.1:%d", rpc), fmt.Sprintf("--net-addr=0.0.0.0:%d", port), fmt.Sprintf("--public-addr=127.0.0.1:%d", port)} {
			if !strings.Contains(lines[i], arg) {
				t.Fatalf("нет %s: %s", arg, lines[i])
			}
		}
	}
	if len(events) < 3 || events[1].Port != 11734 || !strings.Contains(events[1].Info, "11732 занят") {
		t.Fatal(events)
	}
}

func TestDALFailureDiagnostics(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"RPC address already in use :18733", "слушающий порт"},
		{"Loading configuration failed with error", "config.json"},
		{"Library not loaded: /opt/homebrew/lib/example.dylib", "библиотек"},
		{"DAL node data directory is locked by another process", "занята"},
		{"No space left on device", "место"},
		{"Unix.Unix_error(Unix.EACCES)", "прав"},
		{"the L1 node's history mode stores block data for 1 cycles", "истории"},
		{"database or disk is full", "место"},
		{"unknown option '--xyz'", "параметры запуска"},
		{"unexpected failure", "Причина не распознана"},
		{"the DAL node is ready\n" + conflict, "слушающий порт"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			exe, dir, l1, rpc := newDALFixture(t, `echo invoked >>calls
echo "private-data $PWD `+testAddr+`"
cat >&2 <<'MESSAGE'
`+tc.raw+`
MESSAGE
exit 42`)
			var ui string
			err := RunDAL(t.Context(), exe, dir, testAddr, l1, rpc, func(p DALProgress) { ui += p.Info })
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "код 42") {
				t.Fatal(err)
			}
			ui += err.Error()
			for _, bad := range []string{"private-data", dir, testAddr, "example.dylib"} {
				if strings.Contains(ui, bad) {
					t.Fatal("Утечка в журнал", ui)
				}
			}
			if b, err := os.ReadFile(filepath.Join(dir, "calls")); err != nil || string(b) != "invoked\n" {
				t.Fatal("Лишний повтор", string(b), err)
			}
		})
	}
}

func TestDALDoesNotRetryOnChangedNetwork(t *testing.T) {
	exe, dir, _, rpc := newDALFixture(t, `echo invoked >>calls
echo '`+conflict+`' >&2
exit 123`)
	var calls atomic.Int32
	port := loopback(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chains/main/blocks/genesis/hash" {
			testNetwork(w, r)
			return
		}
		if calls.Add(1) == 1 {
			fmt.Fprintf(w, "%q", octez.ChainID)
			return
		}
		fmt.Fprint(w, `"NetXdQprcVkpaWU"`)
	})
	if err := RunDAL(t.Context(), exe, dir, testAddr, port, rpc, nil); !errors.Is(err, invalidNetwork) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "calls")); string(b) != "invoked\n" {
		t.Fatal(string(b))
	}
}

func TestDALConflictBothPorts(t *testing.T) {
	exe, dir, l1, rpc := newDALFixture(t, `echo invoked >>calls
case "$*" in
 *:11734*) echo '`+strings.ReplaceAll(conflict, "11732", "11734")+`' ;;
 *) echo '`+conflict+`' ;;
esac
exit 123`)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := RunDAL(ctx, exe, dir, testAddr, l1, rpc, nil)
	if !errors.Is(err, errDALPort) || !strings.Contains(err.Error(), "11734") {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "calls")); string(b) != "invoked\ninvoked\n" {
		t.Fatal(string(b))
	}
}

func TestDALBoundsAndStages(t *testing.T) {
	var messages []string
	output := &dalOutput{update: func(p DALProgress) { messages = append(messages, p.Info) }}
	for _, part := range []string{"configuration load", "ed successfully", "generating an iden", "tity file\n", strings.Repeat("x", dalTailLimit*3), "the DAL node is ready\n", "the DAL node is ready\n"} {
		n, err := output.Write([]byte(part))
		if n != len(part) || err != nil || len(output.tail) > dalTailLimit {
			t.Fatal(n, err, len(output.tail))
		}
	}
	if len(messages) != 3 || !strings.Contains(messages[1], "идентификатор") || !strings.Contains(messages[2], "подключения") {
		t.Fatal(messages)
	}
}
