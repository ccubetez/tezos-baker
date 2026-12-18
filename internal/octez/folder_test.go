package octez

import "testing"

func TestValidNodeFolder(t *testing.T) {
	for _, name := range []string{"", "node", "node-snapshot-0", "node-snapshot-4022556434"} {
		if !ValidNodeFolder(name) {
			t.Errorf("допустимое имя отклонено: %q", name)
		}
	}
	for _, name := range []string{"node-snapshot-", "node-snapshot-+3", "node-snapshot-3.1", "node-snapshot-8/..", "../node", "/node", "node/", "node-snapshot-3\n", "node-snapshot-١", "node2", "baker", ".", "..", "shadownet"} {
		if ValidNodeFolder(name) {
			t.Errorf("недопустимое имя принято: %q", name)
		}
	}
}
