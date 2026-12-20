package main

import (
	"baker/internal/chain"
	"baker/internal/octez"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"baker/internal/control"
	"baker/internal/desktop"
	"baker/internal/platform"
)

//go:embed package.json
var packageInfo []byte

//go:embed ui/dist
var ui embed.FS

type app struct {
	ctrl             *control.Controller
	window           desktop.Window
	wallet           walletWindow
	origin, token    string
	quit             func()
	home             string
	settings         sync.Mutex
	languageRequired bool
	switched         atomic.Bool
	shown            atomic.Bool
	reopen           func()
}

type apiState struct {
	control.State
	LanguageRequired bool
}

func (a *app) state() apiState { return a.snapshot(false, false) }
func (a *app) snapshot(payouts, governance bool) apiState {
	a.settings.Lock()
	defer a.settings.Unlock()
	s := a.ctrl.ReadTabs(payouts, governance)
	return apiState{State: s, LanguageRequired: a.languageRequired && s.Config.Wizard == "welcome"}
}

func (a *app) open() error { a.shown.Store(true); return a.window.Open(a.origin + "/#" + a.token) }
func (a *app) handler() http.Handler {
	dir, _ := fs.Sub(ui, "ui/dist")
	static := http.FileServer(http.FS(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if "http://"+r.Host != a.origin || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != a.origin {
			http.Error(w, "Forbidden", 403)
			return
		}
		switch r.URL.Path {
		case "/", "/main.js", "/main.css", "/logo.svg":
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			static.ServeHTTP(w, r)
			return
		case "/api/state", "/api/action", "/api/delegators":
		default:
			w.WriteHeader(404)
			return
		}
		if a.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.token)) != 1 {
			w.WriteHeader(403)
			return
		}
		h.Set("Content-Type", "application/json")
		if r.URL.Path == "/api/delegators" && r.Method == "GET" {
			json.NewEncoder(w).Encode(a.ctrl.Directory())
			return
		}
		if r.URL.Path == "/api/state" && r.Method == "GET" {
			json.NewEncoder(w).Encode(a.snapshot(r.Header.Get("X-Payouts") == "1", r.Header.Get("X-Governance") == "1"))
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/action" {
			w.WriteHeader(405)
			return
		}
		var action struct{ Cmd, Value string }
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&action) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		var err error
		switch action.Cmd {
		case "network", "language":
			err = a.preference(action.Cmd, action.Value)
		case "show":
			err = a.open()
		case "quit":
			_ = a.ctrl.Do("stop", "")
			time.AfterFunc(250*time.Millisecond, a.quit)
		case "openTemple":
			err = a.openTempleFor(action.Value)
		case "diagnosticExport":
			err = a.ctrl.ExportDiagnostics(r.Context(), action.Value)
		case "delegatorsCSV":
			err = a.ctrl.ExportParticipants(r.Context(), action.Value)
		case "rewardsCSV":
			err = a.ctrl.ExportRewards(r.Context(), action.Value)
		case "payoutCSV":
			err = a.ctrl.ExportPayouts(r.Context(), action.Value)
		case "choose":
			var path string
			path, err = desktop.ChooseFolderContext(r.Context())
			if err == nil && path != "" {
				err = a.ctrl.Choose(path)
			}
		case "link":
			target := map[string]string{"botfather": "https://t.me/BotFather", "brew": "https://brew.sh/", "brewPackage": "https://github.com/Homebrew/brew/releases/latest", "account": "https://docs.tezos.com/tutorials/join-dal-baker/prepare-account", "docs": "https://docs.tezos.com/tutorials/join-dal-baker", "faucet": "https://faucet.shadownet.teztnets.com", "security": "https://octez.tezos.com/docs/user/key-management.html", "network": "https://teztnets.com/shadownet-about", "octez": "https://octez.tezos.com/docs/introduction/howtoget.html"}[action.Value]
			if chain.Current().Name == "mainnet" {
				if action.Value == "faucet" {
					target = ""
				}
				if action.Value == "network" {
					target = "https://docs.tezos.com/architecture/nodes"
				}
			}
			if target == "" {
				err = errors.New("Ссылка недоступна")
			} else {
				err = desktop.OpenExternal(target)
			}
		default:
			err = a.ctrl.Do(action.Cmd, action.Value)
		}
		if err != nil {
			w.WriteHeader(409)
			json.NewEncoder(w).Encode(map[string]string{"error": control.LocalMessage(err)})
			return
		}
		json.NewEncoder(w).Encode(a.snapshot(r.Header.Get("X-Payouts") == "1", r.Header.Get("X-Governance") == "1"))
	})
}

type session struct {
	Port  int
	Token string
}

func activate(home string) error {
	cl := http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < 36; i++ {
		var s session
		data, _ := os.ReadFile(filepath.Join(home, "session.json"))
		if json.Unmarshal(data, &s) == nil && s.Port > 1024 && s.Port < 65536 {
			req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/action", s.Port), strings.NewReader(`{"Cmd":"show"}`))
			req.Header.Set("Authorization", "Bearer "+s.Token)
			if resp, err := cl.Do(req); err == nil {
				resp.Body.Close()
				if resp.StatusCode == 200 {
					return nil
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("Не удалось открыть окно уже работающего контроллера")
}
func run() error {
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	home := filepath.Join(base, "TezosBaker")
	if err = platform.PrivateDir(home); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(home, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return activate(home)
		}
		return err
	}
	login := len(os.Args) == 3 && os.Args[1] == "--background" && os.Args[2] == "--login"
	bg := login || len(os.Args) == 2 && os.Args[1] == "--background"
	prefs, err := loadPreferences(home)
	if err != nil {
		return err
	}
	if err = octez.SelectNetwork(prefs.Network); err != nil {
		return err
	}
	profile, err := profileDir(home, prefs.Network)
	if err != nil {
		return err
	}
	desktop.SetLanguage(prefs.Language)
	ctrl, err := control.New(profile)
	if err != nil {
		return err
	}
	var meta struct{ Version string }
	if err = json.Unmarshal(packageInfo, &meta); err != nil {
		ctrl.Close()
		return err
	}
	ctrl.InitUpdates(meta.Version)
	ctx, quit := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer quit()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	var key [32]byte
	rand.Read(key[:])
	s := session{ln.Addr().(*net.TCPAddr).Port, hex.EncodeToString(key[:])}
	a := &app{ctrl: ctrl, home: home, reopen: quit, origin: "http://" + ln.Addr().String(), token: s.Token, quit: quit}
	a.initLanguage(prefs)
	if err = platform.Store(home, "session.json", s); err != nil {
		return err
	}
	defer os.Remove(filepath.Join(home, "session.json"))
	if login {
		ctrl.StartAtLogin()
	} else {
		ctrl.Start(bg)
	}
	defer ctrl.Close()
	defer a.window.Close()
	defer a.wallet.close()
	srv := http.Server{Handler: a.handler(), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	finished := make(chan error, 1)
	go func() { finished <- srv.Serve(ln) }()
	defer srv.Close()
	if !bg {
		if err = a.open(); err != nil {
			return err
		}
	}
	select {
	case <-ctx.Done():
		if a.switched.Load() {
			if a.shown.Load() || login {
				os.Args = os.Args[:1]
			}
			return restart
		}
		return nil
	case err = <-finished:
		return err
	}
}
func main() {
	err := run()
	if errors.Is(err, restart) {
		var exe string
		exe, err = os.Executable()
		if err == nil {
			err = syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), os.Environ())
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
