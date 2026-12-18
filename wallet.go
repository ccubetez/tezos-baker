package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"baker/internal/control"
	"baker/internal/desktop"
)

// Вкладка Temple не получает секрет основного окна и не может запускать процессы.
type walletWindow struct {
	mu     sync.Mutex
	stop   func()
	closed bool
}

func (w *walletWindow) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.stop != nil {
		w.stop()
		w.stop = nil
	}
}
func (a *app) openTemple() error { return a.openTempleFor("") }
func (a *app) openTempleFor(intent string) error {
	w := &a.wallet
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return errors.New("Приложение завершает работу")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return errors.New("Не удалось открыть локальную страницу Temple")
	}
	id := rand.Text()
	if err = a.ctrl.StartWalletFor(id, intent); err != nil {
		ln.Close()
		return err
	}
	if w.stop != nil {
		w.stop()
		w.stop = nil
	}
	var bytes [32]byte
	rand.Read(bytes[:])
	secret := hex.EncodeToString(bytes[:])
	origin := "http://" + ln.Addr().String()
	srv := &http.Server{Handler: walletHandler(origin, secret, id, a.ctrl.WalletCall, func() string { return a.ctrl.Read().Language }), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go func() { _ = srv.Serve(ln) }()
	stop, err := desktop.OpenChrome(origin + "/#" + secret)
	if err != nil {
		a.ctrl.CloseWallet(id)
		_ = srv.Close()
		_ = ln.Close()
		return err
	}
	closeSession := sync.OnceFunc(func() {
		stop()
		a.ctrl.CloseWallet(id)
		_ = srv.Close()
		_ = ln.Close()
	})
	timer := time.AfterFunc(control.WalletTTL, closeSession)
	w.stop = func() { timer.Stop(); closeSession() }
	return nil
}

type walletCallback func(context.Context, string, control.WalletAction) (control.WalletView, error)

func walletHandler(origin, token, id string, call walletCallback, language ...func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		src := r.Header.Get("Origin")
		if "http://"+r.Host != origin || (src != "" && src != origin) || r.URL.RawQuery != "" {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/", "/wallet.js", "/wallet.css", "/logo.svg":
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			path := r.URL.Path
			if path == "/" {
				path = "/wallet.html"
			}
			data, err := ui.ReadFile("ui/dist" + path)
			if err != nil {
				w.WriteHeader(404)
				return
			}
			h.Set("Content-Type", map[string]string{"/wallet.html": "text/html; charset=utf-8", "/wallet.js": "text/javascript; charset=utf-8", "/wallet.css": "text/css; charset=utf-8", "/logo.svg": "image/svg+xml"}[path])
			_, _ = w.Write(data)
			return
		case "/api":
		default:
			w.WriteHeader(404)
			return
		}
		if r.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		if src != origin || token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.WriteHeader(403)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(415)
			return
		}
		var action control.WalletAction
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&action) != nil || action.Cmd == "" || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		view, err := call(r.Context(), id, action)
		h.Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(409)
			out := map[string]string{"error": control.LocalMessage(err)}
			if len(language) > 0 {
				out["Language"] = language[0]()
			}
			json.NewEncoder(w).Encode(out)
			return
		}
		json.NewEncoder(w).Encode(view)
	})
}
