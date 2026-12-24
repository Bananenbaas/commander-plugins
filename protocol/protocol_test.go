package protocol_test

import (
	"strings"
	"testing"

	"github.com/Bananenbaas/commander-plugins/protocol"
)

func TestValidID(t *testing.T) {
	all := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_-0123456789"
	for _, id := range []string{"a", all, "star-citizen", "gear_down", "AZ09", strings.Repeat("x", 64)} {
		if !protocol.ValidID(id) {
			t.Errorf("ValidID(%q) = false, want true", id)
		}
	}
	for _, id := range []string{"", "a.b", ".ab", "ab.", "a b", "é", "a\n", strings.Repeat("x", 65)} {
		if protocol.ValidID(id) {
			t.Errorf("ValidID(%q) = true, want false", id)
		}
	}
}
