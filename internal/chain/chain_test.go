package chain

import "testing"

func TestNetworkSelection(t *testing.T) {
	want, err := Lookup("shadownet")
	if err != nil || want.ID != "NetXsqzbfFenSTS" || want != Current() {
		t.Fatalf("unexpected default %+v", Current())
	}
	for _, name := range []string{"", " mainnet", "MAINNET", "sandbox", "shadownet/..", "--network"} {
		if Select(name) == nil || Current() != want {
			t.Fatalf("accepted network %q", name)
		}
	}
	if Select("shadownet") != nil || Select("shadownet") != nil || Select("mainnet") == nil || Current() != want {
		t.Fatal("network must stay fixed during a session")
	}
}
