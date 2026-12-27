package protocol_test

import (
	"errors"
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

func TestFailedLine(t *testing.T) {
	c, w := sender()
	for _, f := range []protocol.Failure{
		{ID: "eject", Reason: "The game isn't connected."},
		{ID: "gear"},
		{ID: "gear", Reason: strings.Repeat("é", 201)},
	} {
		if err := c.Fail(f); err != nil {
			t.Fatal(err)
		}
	}
	wantWrites(t, w,
		`{"failed":{"id":"eject","reason":"The game isn't connected."}}`+"\n",
		`{"failed":{"id":"gear"}}`+"\n",
		`{"failed":{"id":"gear","reason":"`+strings.Repeat("é", 200)+`"}}`+"\n")
}

func TestFailedLineWithABadIDIsNotWritten(t *testing.T) {
	c, w := sender()
	for _, id := range []string{"", "no spaces", strings.Repeat("a", 65)} {
		if err := c.Fail(protocol.Failure{ID: id}); !errors.Is(err, protocol.ErrBadID) {
			t.Errorf("%.20q: %v", id, err)
		}
	}
	if err := c.Fail(protocol.Failure{ID: "gear"}); err != nil {
		t.Errorf("after a bad id: %v", err)
	}
	wantWrites(t, w, `{"failed":{"id":"gear"}}`+"\n")
}
