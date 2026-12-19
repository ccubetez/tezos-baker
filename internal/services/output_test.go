package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartupMarker(t *testing.T) {
	for _, tc := range [][2]string{{"octez-baker", "Baker"}, {"octez-accuser", "Accuser"}} {
		out := observe(tc[0])
		for _, msg := range []string{"gc_setup.gc_space_overhead_changed\n", "baker for protocol PtUSHuaiA2pg is now running\n", "prefix " + tc[1] + " 26.0 (39d08eee) for PtUSHuaiA2pg started.\n", "other process\n", tc[1] + " 26.0 (39d08eee) for PtUSHuaiA2pg star"} {
			out.Write([]byte(msg))
			select {
			case <-out.ready:
				t.Fatal("преждевременный запуск", msg)
			default:
			}
		}
		out.Write([]byte("ted.\r\n"))
		select {
		case <-out.ready:
		default:
			t.Fatal("не обнаружен запуск", tc[0])
		}
		out.Write([]byte(tc[1] + " 26.0 (39d08eee) for PtUSHuaiA2pg started.\n"))
		out.Write([]byte(strings.Repeat("x", 2*outputLimit)))
		if len(out.tail) != outputLimit {
			t.Fatal("не ограничен буфер")
		}
	}
}
func TestKnownCausesAndPrivacy(t *testing.T) {
	for _, tc := range [][2]string{
		{"Octez: cannot find Zcash params", "Sapling"},
		{"Node version is Octez 24.0", "протокол"},
		{"Failed to register profiles, DAL node is not reachable.", "профиль узла DAL"},
		{"dyld[147]: Library not loaded", "библиотеки"},
		{"too many open files", "лимит"},
		{"failed to sign", "подписант"},
		{"high watermark", "историю подписи"},
		{"Error: unknown", "не подтвердил запуск"},
		{"[gc_setup.gc_space_overhead_changed] baker: default space_overhead changed: 40 (default 120)", "не подтвердил запуск"},
	} {
		out := observe("octez-baker")
		out.Write([]byte("/Users/Secret/Library/Application Support/\n" + tc[0] + "\n" + consensus.Public))
		msg := out.failure(nil).Error()
		if !strings.Contains(msg, tc[1]) || strings.Contains(msg, consensus.Public) || strings.Contains(msg, "Secret") || !strings.Contains(msg, "код 0") {
			t.Error(msg)
		}
	}
}
func TestBakerDiesBeforeStable(t *testing.T) {
	for _, tc := range []struct{ name, exit, expect string }{
		{"octez-baker", "echo 'cannot find Zcash params /secret/example' >&2; exit 23", "код 23"},
		{"octez-accuser", "kill -TERM $$", "сигнал 15"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "Application Support")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			lk, err := reserve(dir, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			defer lk.Close()
			binaries := tools{Baker: filepath.Join(dir, "octez-baker"), Accuser: filepath.Join(dir, "octez-accuser"), NodeShare: filepath.Join(dir, "node", "share")}
			for exe, role := range map[string]string{binaries.Baker: "Baker", binaries.Accuser: "Accuser"} {
				action := "exec /bin/sleep 25"
				if filepath.Base(exe) == tc.name {
					action = tc.exit
				}
				script := "#!/bin/sh\ncase \"$XDG_DATA_DIRS\" in \"" + binaries.NodeShare + ":\"*) ;; *) exit 99;; esac\necho '" + role + " 26.0 (39d08eee) for PtUSHuaiA2pg started.'\n" + action + "\n"
				if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			err = supervise(ctx, binaries, []key{consensus}, signer, dir, filepath.Join(dir, "node"), "pass", 18732, 18733, lk, func(string) { t.Error("ложная готовность") })
			if err == nil || !strings.Contains(err.Error(), tc.name) || !strings.Contains(err.Error(), tc.expect) || strings.Contains(err.Error(), "secret") {
				t.Fatal(err)
			}
			if tc.name == "octez-baker" && !strings.Contains(err.Error(), "Sapling") {
				t.Fatal(err)
			}
			lk.Close()
			again, e := reserve(dir, "fixture")
			if e != nil {
				t.Fatal("второй процесс не завершён", e)
			}
			again.Close()
		})
	}
}

func TestAllowlistedDiagnostics(t *testing.T) {
	out := observe("octez-baker")
	out.Write([]byte("starting baker daemon\nstarting baker for protocol PtUSHuai\nFatal error: exception Unix.Unix_error(Unix.ENOENT, \"open\", \"/Users/private/folder\")"))
	if got := out.diagnostic(); got != "starting_agent / ENOENT" {
		t.Fatal(got)
	}
	if s := out.failure(nil).Error(); strings.Contains(s, "private") || !strings.Contains(s, "код 0 · starting_agent / ENOENT") {
		t.Fatal(s)
	}
}

func TestOnlyTransientExitAfterStartup(t *testing.T) {
	for msg, ok := range map[string]bool{
		"DAL node is not reachable":         true,
		"ECONNRESET":                        true,
		"connection closed: high watermark": false,
		"no matching key: ECONNREFUSED":     false,
		"lock held: connection failed":      false,
		"Unknown fatal error":               false,
	} {
		o := observe("octez-baker")
		o.Write([]byte(msg + "\n"))
		if Recoverable(o.failure(nil)) {
			t.Fatal("автозапуск до готовности", msg)
		}
		o.Write([]byte("Baker 26.0 (39d08eee) for PtUSHuaiA2pg started.\n"))
		if Recoverable(o.failure(nil)) != ok {
			t.Fatal("ошибка классификации", msg)
		}
	}
}
