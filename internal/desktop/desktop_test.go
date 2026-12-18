package desktop

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestAddresses(t *testing.T) {
	for _, s := range []string{"http://127.0.0.1:8080/#abc", "http://127.0.0.1:123/?demo=1#foo"} {
		if !validLocal(s) {
			t.Errorf("valid endpoint rejected: %q", s)
		}
	}
	for _, s := range []string{"http://127.0.0.1/", "http://127.0.0.1:70000/", "https://127.0.0.1:8832", "http://127.0.0.1:555/\nshow", "http://127.0.0.1:1234@outside.example", "http://user@127.0.0.1:1234", "javascript:void(0)", "file:///etc/hosts"} {
		if validLocal(s) {
			t.Errorf("invalid endpoint accepted: %q", s)
		}
	}
	for _, s := range []string{"http://outside.example/", "file:///etc/hosts", "https:///fragment", "https://user@outside.example", "javascript:alert(1)"} {
		if OpenExternal(s) == nil {
			t.Errorf("invalid external link accepted: %q", s)
		}
	}
}

func TestWindowPipe(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", `read -r first; [ "$first" = "http://127.0.0.1:8000/#test" ] || exit 1; echo ready; read -r msg; [ "$msg" = show ] || exit 2; read -r msg || exit 0; exit 3`)
	const endpoint = "http://127.0.0.1:8000/#test"
	h, err := startWindow(endpoint, cmd)
	if err != nil {
		t.Fatal(err)
	}
	w := &Window{child: h}
	t.Cleanup(w.Close)
	if err = w.Open(endpoint); err != nil || w.child != h {
		t.Fatal("failed to reactivate original window", err)
	}
	w.Close()
	w.Close()
	if !cmd.ProcessState.Success() {
		t.Fatal("window child did not exit cleanly")
	}
}

func TestHelperFailure(t *testing.T) {
	if h, err := startWindow("http://127.0.0.1:8080/#test", exec.Command("/bin/sh", "-c", "exit 1")); err == nil || h != nil {
		t.Fatal("missing webkit should be detected")
	}
}

// BAKER_NATIVE_TEST=1 go test -v -count=1 ./internal/desktop
func TestNativeWebKit(t *testing.T) {
	if os.Getenv("BAKER_NATIVE_TEST") != "1" {
		t.Skip("requires GUI with WebKit")
	}
	loaded := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/loaded" {
			txt, _ := io.ReadAll(io.LimitReader(r.Body, 40))
			select {
			case loaded <- string(txt):
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Test</title><script>fetch('/loaded',{method:'POST',body:location.hash})</script>`)
	}))
	defer srv.Close()
	endpoint := srv.URL + "/#test-auth"
	cmd := windowCommand()
	cmd.Stderr = os.Stderr
	h, err := startWindow(endpoint, cmd)
	if err != nil {
		t.Fatal(err)
	}
	w := &Window{child: h}
	t.Cleanup(w.Close)
	if strings.Contains(cmd.String(), "test-auth") {
		t.Fatal("token in command arguments")
	}
	select {
	case greeting := <-loaded:
		if greeting != "#test-auth" {
			t.Fatal("UI did not receive auth token")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("webview did not load JS")
	}
	if err := w.Open(endpoint); err != nil || w.child != h {
		t.Fatal("reactivation failed", err)
	}
	w.Close()
	if !cmd.ProcessState.Success() {
		t.Fatal("native webview failed to exit on EOF")
	}
}
func TestBrowserHandoff(t *testing.T) {
	const target = "http://127.0.0.1:48191/#sensitive"
	start, cancel, err := handoff(target)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if strings.Contains(start, "sensitive") {
		t.Fatal("the browser received the token as an argument")
	}
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", start, nil)
	req.Header.Set("Origin", "https://example.org")
	denied, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	denied.Body.Close()
	if denied.StatusCode != 404 || denied.Header.Get("Location") != "" {
		t.Fatal("cross-origin request accepted")
	}
	ok, err := client.Get(start)
	if err != nil {
		t.Fatal(err)
	}
	ok.Body.Close()
	if ok.StatusCode != 302 || ok.Header.Get("Location") != target || ok.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("launch redirect failed")
	}
	again, err := client.Get(start)
	if err == nil {
		again.Body.Close()
		if again.StatusCode != 404 {
			t.Fatal("link can be reused")
		}
	}
}

func TestCancelFolder(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	f, err := ChooseFolderContext(ctx)
	if f != "" || err == nil {
		t.Fatal("cancelled folder dialog returned a valid path")
	}
}
