package services

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"baker/internal/account"
	"baker/internal/octez"
)

// Фиктивная публичная пара. Ключ состоит из байтов 0..31.
var socketKey = key{"consensus", "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF", "edpkteE38F3sjXHPrNR1sfRMgdjXsSLDeJnBPAewkBtN5nmV3KcA7Q"}

func socketFrames() ([]byte, []byte) {
	hash, pub, _ := account.Ed25519Public(socketKey.Address, socketKey.Public)
	return append([]byte{0, 22, 1, 0}, hash...), append([]byte{0, 34, 0, 0}, pub...)
}

func TestPublicFrame(t *testing.T) {
	request, reply := socketFrames()
	for _, change := range []int{-1, 0, 1, 2, 3, 4, 35, 36} {
		var sent bytes.Buffer
		b := bytes.Clone(reply)
		if change == len(b) {
			b = b[:len(b)-1]
		} else if change >= 0 {
			b[change] ^= 1
		}
		c := struct {
			io.Reader
			io.Writer
		}{bytes.NewReader(b), &sent}
		if err := checkPublicFrame(c, socketKey); (err == nil) != (change == -1) || !bytes.Equal(sent.Bytes(), request) {
			t.Fatalf("кадр %d: %v", change, err)
		}
	}
	for _, k := range []key{consensus, {"consensus", companion.Address, socketKey.Public}, {}} {
		var buf bytes.Buffer
		if err := checkPublicFrame(&buf, k); err == nil || buf.Len() != 0 {
			t.Fatal("некорректная пара")
		}
	}
}

func TestMainnetManagedOnly(t *testing.T) {
	if os.Getenv("TEST_MAINNET_SERVICES_CHILD") != "1" {
		if signerBase(t.Context(), socketKey.Address) != signer || !strings.Contains(strings.Join(managedArgs(socketKey.Address, needSocket(t.Context())), " "), "launch http signer --address 127.0.0.1 --port 6732") {
			t.Fatal("изменён профиль Shadownet")
		}
		c := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainnetManagedOnly$")
		c.Env = append(os.Environ(), "TEST_MAINNET_SERVICES_CHILD=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	if err := octez.SelectNetwork("mainnet"); err != nil {
		t.Fatal(err)
	}
	head := octez.Status{ChainID: octez.ChainID, Synced: true, Protocol: account.BindProtocol, Peers: 1, HeadTime: time.Now()}
	if !readyNode(head) {
		t.Fatal("не принят корректный блок")
	}
	for _, alter := range []func(*octez.Status){
		func(s *octez.Status) { s.Protocol = "other" }, func(s *octez.Status) { s.Peers = -1 }, func(s *octez.Status) { s.ChainID = "NetXsqzbfFenSTS" }, func(s *octez.Status) { s.HeadTime = time.Now().Add(20 * time.Second) },
	} {
		copy := head
		alter(&copy)
		if readyNode(copy) {
			t.Fatal("неверное состояние узла")
		}
	}
	sock := socketPath(socketKey.Address)
	base := signerBase(t.Context(), socketKey.Address)
	args := strings.Join(managedArgs(socketKey.Address, needSocket(t.Context())), " ")
	if len(sock) > 103 || base != "unix://"+sock || strings.Contains(args, "6732") || !strings.Contains(args, "launch local signer --socket "+sock+" --check-high-watermark --magic-bytes 0x11,0x12,0x13") {
		t.Fatal("небезопасный профиль", args)
	}
	if !strings.HasSuffix(strings.Join(global("dir", 18732), " "), "--chain NetXdQprcVkpaWU") {
		t.Fatal("не выбран Mainnet")
	}
	keys := []key{socketKey}
	if confirmKeys(t.Context(), base, keys) == nil {
		t.Fatal("без управляемого подписанта")
	}
	s := &managedSocket{k: socketKey, pid: os.Getpid()}
	activeSocket.Store(s)
	defer activeSocket.Store(nil)
	if confirmKeys(t.Context(), signer, keys) == nil {
		t.Fatal("разрешён внешний подписант")
	}
	for _, ks := range [][]key{{consensus, companion}, {consensus}, {{"consensus", socketKey.Address, consensus.Public}}} {
		if _, err := socketSigner(t.Context(), ks); err == nil {
			t.Fatal("неверный ключ")
		}
	}
	dir := t.TempDir()
	w, err := profile(t.Context(), dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(w, "secret_keys"))
	if err != nil || !bytes.Contains(raw, []byte(base+"?pkh="+socketKey.Address)) || bytes.Contains(raw, []byte("http")) {
		t.Fatal("неверная ссылка")
	}
	if bin := os.Getenv("OCTEZ_SERVICES_TEST_BIN"); bin != "" {
		port := mockNode(t, octez.ChainID)
		// show address может пользоваться кэшем. Отдельно проверяем
		// разбор локатора без ключа в кэше и без настоящего подписанта.
		probe := t.TempDir()
		missing := "unix://" + filepath.Join(probe, "missing.sock") + strings.TrimPrefix(signerLocator(t.Context(), socketKey.Address), base)
		resp, e := command(t.Context(), filepath.Join(bin, "octez-client"), probe, append(global(probe, port), "import", "secret", "key", "consensus", missing)...).CombinedOutput()
		if e == nil || bytes.Contains(resp, []byte("Cannot parse")) || bytes.Contains(resp, []byte("Missing the query parameter")) {
			t.Fatalf("CLI Unix URI: %v %s", e, resp)
		}
		out, err := command(t.Context(), filepath.Join(bin, "octez-client"), w, append(global(w, port), "show", "address", "consensus")...).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte(socketKey.Public)) || !bytes.Contains(out, []byte(socketKey.Address)) {
			t.Fatalf("CLI: %v %s", err, out)
		}
	}
}

func TestSocketPathProtectsExistingFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "signer.sock")
	if err := checkSocketPath(path); err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(path, []byte("existing"), 0600) != nil || checkSocketPath(path) == nil {
		t.Fatal("чужой файл")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "existing" {
		t.Fatal("изменён чужой файл")
	}
	link := filepath.Join(t.TempDir(), "link")
	if os.Symlink(filepath.Dir(path), link) != nil || checkSocketPath(filepath.Join(link, "else.sock")) == nil {
		t.Fatal("ссылка на каталог")
	}
}

func TestPrivateSocket(t *testing.T) {
	s := &managedSocket{k: socketKey, pid: os.Getpid()}
	path := socketPath(socketKey.Address)
	if err := checkSocketPath(path); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(filepath.Dir(path))
	listener, err := net.Listen("unix", path)
	if errors.Is(err, syscall.EPERM) {
		t.Skip("AF_UNIX недоступен в среде тестирования")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	valid := make(chan bool, 1)
	go func() {
		c, e := listener.Accept()
		if e != nil {
			valid <- false
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(2 * time.Second))
		request, reply := socketFrames()
		b := make([]byte, len(request))
		_, e = io.ReadFull(c, b)
		valid <- e == nil && bytes.Equal(b, request)
		c.Write(reply)
	}()
	if err := s.check(t.Context()); err != nil || !<-valid {
		t.Fatalf("публичная проверка: %v", err)
	}
	s.pid++
	if err := s.check(t.Context()); err == nil {
		t.Fatal("принят чужой PID")
	}
}
