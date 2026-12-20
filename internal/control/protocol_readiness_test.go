package control

import (
	"testing"

	"baker/internal/account"
	"baker/internal/install"
)

func TestProtocolReadiness(t *testing.T) {
	const (
		viennaA = "PsViennaAZVMmEM7Fm8VfaY6fyRkyLiN7Cv96jM2yJywf24zK1N"
		viennaB = "PtViennaBpBo7SqMhW2PbXBeBDnKS4QyyaBb3pQNkAx86WL8Ezc"
	)
	for _, hash := range []string{protocolUshuaia, protocolUshuaia2, viennaA, viennaB} {
		if !account.ValidProtocolHash(hash) {
			t.Fatalf("неверный хеш протокола %q", hash)
		}
	}
	for _, phase := range []string{"", "proposal", "exploration", "cooldown", "promotion", "other"} {
		if got := protocolReadiness(protocolUshuaia, protocolUshuaia2, phase, "26.1"); got != "none" {
			t.Errorf("%s: %s", phase, got)
		}
	}
	for _, tc := range []struct{ from, to, version, want string }{
		{protocolUshuaia, protocolUshuaia2, "26.0", "ready"},
		{protocolUshuaia, protocolUshuaia2, "26.1", "ready"},
		{protocolUshuaia, protocolUshuaia2, "25.3", "upgrade"},
		{protocolUshuaia, protocolUshuaia2, "", "unknown"},
		{protocolUshuaia, protocolUshuaia2, "26.1~rc1", "unknown"},
		{protocolUshuaia, protocolUshuaia2, "26.2", "unknown"},
		{"", protocolUshuaia2, "26.1", "unknown"},
		{protocolUshuaia2, protocolUshuaia2, "26.1", "unknown"},
		{protocolUshuaia, protocolUshuaia2[:8], "26.1", "unknown"},
		{protocolUshuaia2, viennaA, "26.0", "unknown"},
		{protocolUshuaia2, viennaB, install.OctezVersion, "unknown"},
		{protocolUshuaia2, viennaB, "27.0", "unknown"},
	} {
		if got := protocolReadiness(tc.from, tc.to, "adoption", tc.version); got != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

func TestProtocolReadinessRequiresVerifiedNewerTarget(t *testing.T) {
	for _, pinned := range []string{"", "25.3", "26.2", "99.0"} {
		if got := octezReadiness("26.0", pinned, []string{"25.3", "26.1"}, []string{"26.0"}); got != "unknown" {
			t.Errorf("предложено неподходящее обновление %q: %s", pinned, got)
		}
	}
}
