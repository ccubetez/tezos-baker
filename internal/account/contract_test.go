package account

import "testing"

func TestValidContract(t *testing.T) {
	const kt = "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"
	if !ValidContract(kt) || Valid(kt) {
		t.Fatal("адрес KT1 не распознан")
	}
	for _, s := range []string{"", "KT1", kt[:35], kt[:35] + "p", kt + "0", " " + kt, testAddr} {
		if ValidContract(s) {
			t.Fatalf("недопустимый контракт %q", s)
		}
	}
}
