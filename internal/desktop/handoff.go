package desktop

import (
	"crypto/rand"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// Если нет встроенного WebKit, браузер получает только одноразовую ссылку.
// Сам токен не оказывается в аргументах xdg-open или open.
func handoff(raw string) (string, func(), error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	host := ln.Addr().String()
	path := "/" + rand.Text()
	var used atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 3 * time.Second, MaxHeaderBytes: 8192}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != host || r.RequestURI != path || r.Header.Get("Origin") != "" || r.Referer() != "" || !used.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Location", raw)
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusFound)
		_ = ln.Close()
	})
	go func() { _ = srv.Serve(ln) }()
	closeServer := func() { _ = srv.Close(); _ = ln.Close() }
	timer := time.AfterFunc(45*time.Second, closeServer)
	return "http://" + host + path, func() { timer.Stop(); closeServer() }, nil
}
