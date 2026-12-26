package protocol_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander-plugins/protocol"
)

type writes []string

func (w *writes) Write(p []byte) (int, error) {
	*w = append(*w, string(p))
	return len(p), nil
}

func sender() (*protocol.Conn, *writes) {
	w := new(writes)
	return protocol.New(strings.NewReader(""), w), w
}

func receiver(input string) *protocol.Conn {
	return protocol.New(strings.NewReader(input), io.Discard)
}

func wantWrites(t *testing.T, got *writes, want ...string) {
	t.Helper()
	if !reflect.DeepEqual([]string(*got), want) {
		t.Errorf("written:\n%q\nwant:\n%q", []string(*got), want)
	}
}

func wantMessage(t *testing.T, c *protocol.Conn, want protocol.Message) {
	t.Helper()
	got, err := c.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Next = %s, want %s", asJSON(got), asJSON(want))
	}
}

func wantNextError(t *testing.T, c *protocol.Conn, want error) {
	t.Helper()
	got, err := c.Next()
	if !errors.Is(err, want) {
		t.Errorf("Next error = %v, want %v", err, want)
	}
	if got != (protocol.Message{}) {
		t.Errorf("Next = %s with an error, want no message", asJSON(got))
	}
}

func asJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

func TestHelloLine(t *testing.T) {
	c, w := sender()
	err := c.SendHello(protocol.Hello{
		Values:  []protocol.Entry{{ID: "shields", Name: "Shields"}},
		Actions: []protocol.Entry{{ID: "gear", Name: "Landing gear"}},
		Signals: []protocol.Entry{{ID: "shields_low", Name: "Shields low"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"hello":{"protocol":1,"values":[{"id":"shields","name":"Shields"}],"actions":[{"id":"gear","name":"Landing gear"}],"signals":[{"id":"shields_low","name":"Shields low"}]}}`+"\n")
}

func TestHelloLineWithEveryField(t *testing.T) {
	c, w := sender()
	err := c.SendHello(protocol.Hello{
		Values: []protocol.Entry{{ID: "drive", Name: "Quantum drive", Group: "Quantum travel", Examples: []string{"Off", "Ready"}}},
		Actions: []protocol.Entry{
			{ID: "next", Name: "Mode: next", Group: "Ship", Set: "Mode", Choice: "Next", Relative: true},
			{ID: "eject", Name: "Eject", Group: "Danger zone", Confirm: true, Warning: "You can lose your ship."},
		},
		Signals: []protocol.Entry{{ID: "gear_down", Name: "Gear down", Group: "Ship"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"hello":{"protocol":1,`+
		`"values":[{"id":"drive","name":"Quantum drive","group":"Quantum travel","example":["Off","Ready"]}],`+
		`"actions":[{"id":"next","name":"Mode: next","group":"Ship","set":"Mode","choice":"Next","relative":true},`+
		`{"id":"eject","name":"Eject","group":"Danger zone","confirm":true,"warning":"You can lose your ship."}],`+
		`"signals":[{"id":"gear_down","name":"Gear down","group":"Ship"}]}}`+"\n")
}

func TestHelloCutsEveryFieldAndLeavesTheCallersAlone(t *testing.T) {
	c, w := sender()
	long := strings.Repeat("é", 300)
	examples := slices.Repeat([]string{long}, 21)
	h := protocol.Hello{Actions: []protocol.Entry{
		{ID: "gear", Name: "Gear", Group: long, Examples: examples, Set: long, Choice: long, Warning: long},
	}}
	if err := c.SendHello(h); err != nil {
		t.Fatal(err)
	}
	var got struct{ Hello protocol.Hello }
	if err := json.Unmarshal([]byte((*w)[0]), &got); err != nil {
		t.Fatal(err)
	}
	short := strings.Repeat("é", 64)
	want := protocol.Entry{
		ID: "gear", Name: "Gear", Group: short, Examples: slices.Repeat([]string{short}, 20),
		Set: short, Choice: short, Warning: strings.Repeat("é", 200),
	}
	if !reflect.DeepEqual(got.Hello.Actions[0], want) {
		t.Errorf("written %+v", got.Hello.Actions[0])
	}
	if h.Actions[0].Group != long || len(examples) != 21 || examples[0] != long {
		t.Error("SendHello changed the caller's list")
	}
}

func TestHelloWritesEmptyLists(t *testing.T) {
	c, w := sender()
	if err := c.SendHello(protocol.Hello{}); err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"hello":{"protocol":1,"values":[],"actions":[],"signals":[]}}`+"\n")
}

func TestHelloAlwaysSaysOurProtocol(t *testing.T) {
	c, w := sender()
	if err := c.SendHello(protocol.Hello{Protocol: 9}); err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"hello":{"protocol":1,"values":[],"actions":[],"signals":[]}}`+"\n")
}

func TestHelloCutsNamesAndLeavesTheCallersAlone(t *testing.T) {
	c, w := sender()
	long := strings.Repeat("é", 70)
	h := protocol.Hello{Actions: []protocol.Entry{{ID: "gear", Name: long}}}
	if err := c.SendHello(h); err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"hello":{"protocol":1,"values":[],"actions":[{"id":"gear","name":"`+strings.Repeat("é", 64)+`"}],"signals":[]}}`+"\n")
	if h.Actions[0].Name != long {
		t.Error("SendHello changed the caller's list")
	}
}

func TestHelloRefusesDuplicateID(t *testing.T) {
	twice := []protocol.Entry{{ID: "gear", Name: "Gear"}, {ID: "gear", Name: "Gear again"}}
	for name, h := range map[string]protocol.Hello{
		"values":  {Values: twice},
		"actions": {Actions: twice},
		"signals": {Signals: twice},
	} {
		c, w := sender()
		if err := c.SendHello(h); !errors.Is(err, protocol.ErrBadID) {
			t.Errorf("%s: error = %v, want ErrBadID", name, err)
		}
		wantWrites(t, w)
	}
}

func TestHelloAllowsOneIDInSeveralLists(t *testing.T) {
	gear := []protocol.Entry{{ID: "gear", Name: "Gear"}}
	c, _ := sender()
	if err := c.SendHello(protocol.Hello{Values: gear, Actions: gear, Signals: gear}); err != nil {
		t.Errorf("SendHello: %v", err)
	}
}

func TestHelloRefusesInvalidID(t *testing.T) {
	c, w := sender()
	err := c.SendHello(protocol.Hello{Signals: []protocol.Entry{{ID: "gear.down", Name: "Gear down"}}})
	if !errors.Is(err, protocol.ErrBadID) {
		t.Errorf("error = %v, want ErrBadID", err)
	}
	wantWrites(t, w)
}

func TestBadIDErrorNamesTheID(t *testing.T) {
	c, _ := sender()
	err := c.SendHello(protocol.Hello{Signals: []protocol.Entry{{ID: "gear", Name: "Gear"}, {ID: "gear.down", Name: "Gear down"}}})
	if err == nil || !strings.Contains(err.Error(), "gear.down") {
		t.Errorf("error = %v, want one that names gear.down", err)
	}
}

func TestInvalidUTF8ArrivesAsReplacementCharacter(t *testing.T) {
	c, w := sender()
	if err := c.Send([]protocol.Value{{ID: "fuel", Text: "a\xffb"}}, nil); err != nil {
		t.Fatal(err)
	}
	var got struct{ Value struct{ Text string } }
	if err := json.Unmarshal([]byte(strings.Join(*w, "")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value.Text != "a\ufffdb" {
		t.Errorf("text = %q, want %q", got.Value.Text, "a\ufffdb")
	}
}

func TestValueLines(t *testing.T) {
	for _, tt := range []struct {
		name  string
		value protocol.Value
		want  string
	}{
		{"text", protocol.Value{ID: "fuel", Text: "80%"}, `{"value":{"id":"fuel","text":"80%"}}`},
		{"cleared", protocol.Value{ID: "fuel"}, `{"value":{"id":"fuel","text":""}}`},
		{"color", protocol.Value{ID: "fuel", Text: "5%", Color: "#ff3030"}, `{"value":{"id":"fuel","text":"5%","color":"#ff3030"}}`},
		{"symbol", protocol.Value{ID: "gear", Text: "Down", Symbol: "gear-down"}, `{"value":{"id":"gear","text":"Down","symbol":"gear-down"}}`},
		{"symbol of an empty text", protocol.Value{ID: "gear", Symbol: "gear-down"}, `{"value":{"id":"gear","text":"","symbol":"gear-down"}}`},
		{"picture without its symbol", protocol.Value{ID: "fuel", Symbol: "fuel-low", Picture: "pictures/fuel.png"}, `{"value":{"id":"fuel","picture":"pictures/fuel.png"}}`},
		{"picture", protocol.Value{ID: "fuel", Text: "80%", Picture: "pictures/fuel.png"}, `{"value":{"id":"fuel","picture":"pictures/fuel.png"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, w := sender()
			if err := c.Send([]protocol.Value{tt.value}, nil); err != nil {
				t.Fatal(err)
			}
			wantWrites(t, w, tt.want+"\n")
		})
	}
}

func TestSendIsOneWrite(t *testing.T) {
	c, w := sender()
	err := c.Send(
		[]protocol.Value{{ID: "fuel", Text: "80%"}, {ID: "shields", Text: "74"}},
		[]protocol.Signal{{ID: "gear", On: true}, {ID: "lights", On: false}},
	)
	if err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"signal":{"id":"gear","on":true}}
{"signal":{"id":"lights","on":false}}
{"value":{"id":"fuel","text":"80%"}}
{"value":{"id":"shields","text":"74"}}
`)
}

func TestSendNothingWritesNothing(t *testing.T) {
	c, w := sender()
	if err := c.Send(nil, nil); err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w)
}

func TestTextCutAt64Runes(t *testing.T) {
	c, w := sender()
	if err := c.Send([]protocol.Value{{ID: "fuel", Text: strings.Repeat("é", 70)}}, nil); err != nil {
		t.Fatal(err)
	}
	wantWrites(t, w, `{"value":{"id":"fuel","text":"`+strings.Repeat("é", 64)+`"}}`+"\n")
}

func TestLogCut(t *testing.T) {
	c, w := sender()
	if sent, err := c.Log(strings.Repeat("é", 300)); !sent || err != nil {
		t.Fatalf("Log = %v, %v", sent, err)
	}
	wantWrites(t, w, `{"log":"`+strings.Repeat("é", 200)+`"}`+"\n")
}

func TestLineTooLong(t *testing.T) {
	c, w := sender()
	err := c.Send(
		[]protocol.Value{{ID: "fuel", Text: "80%"}, {ID: "ship", Picture: strings.Repeat("x", 70_000)}},
		[]protocol.Signal{{ID: "gear", On: true}},
	)
	if !errors.Is(err, protocol.ErrLineTooLong) {
		t.Errorf("error = %v, want ErrLineTooLong", err)
	}
	wantWrites(t, w)
}

func TestLongestLine(t *testing.T) {
	empty := len(`{"value":{"id":"ship","picture":""}}` + "\n")
	fits := protocol.Value{ID: "ship", Picture: strings.Repeat("x", protocol.MaxLine-empty)}
	c, w := sender()
	if err := c.Send([]protocol.Value{fits, fits}, nil); err != nil {
		t.Fatalf("a line of exactly MaxLine: %v", err)
	}
	if len(*w) != 1 || len((*w)[0]) != 2*protocol.MaxLine {
		t.Errorf("got %d writes, want one of two lines of MaxLine", len(*w))
	}

	c, w = sender()
	fits.Picture += "x"
	if err := c.Send([]protocol.Value{fits}, nil); !errors.Is(err, protocol.ErrLineTooLong) {
		t.Errorf("one byte more: error = %v, want ErrLineTooLong", err)
	}
	wantWrites(t, w)
}

func TestHelloTooLong(t *testing.T) {
	var many []protocol.Entry
	for i := range 2000 {
		many = append(many, protocol.Entry{ID: fmt.Sprintf("value-%d", i), Name: "A value among many"})
	}
	c, w := sender()
	if err := c.SendHello(protocol.Hello{Values: many}); !errors.Is(err, protocol.ErrLineTooLong) {
		t.Errorf("error = %v, want ErrLineTooLong", err)
	}
	wantWrites(t, w)
}

type brokenWriter struct{ err error }

func (w brokenWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	return len(p), nil
}

func TestWriteErrorIsReturned(t *testing.T) {
	broken := errors.New("broken pipe")
	c := protocol.New(strings.NewReader(""), brokenWriter{broken})
	if err := c.SendHello(protocol.Hello{}); !errors.Is(err, broken) {
		t.Errorf("SendHello error = %v, want %v", err, broken)
	}
	if err := c.Send(nil, []protocol.Signal{{ID: "gear"}}); !errors.Is(err, broken) {
		t.Errorf("Send error = %v, want %v", err, broken)
	}
	if sent, err := c.Log("hi"); sent || !errors.Is(err, broken) {
		t.Errorf("Log = %v, %v, want false, %v", sent, err, broken)
	}
}

type partWriter struct {
	err   error
	calls int
}

func (w *partWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		return 10, w.err
	}
	return len(p), nil
}

func TestWriteErrorIsFinal(t *testing.T) {
	broken := errors.New("broken pipe")
	hello := func(c *protocol.Conn) error { return c.SendHello(protocol.Hello{}) }
	send := func(c *protocol.Conn) error { return c.Send(nil, []protocol.Signal{{ID: "gear"}}) }
	log := func(c *protocol.Conn) error {
		sent, err := c.Log("hi")
		if sent {
			t.Error("Log says sent after a write error")
		}
		return err
	}
	for name, first := range map[string]func(*protocol.Conn) error{"SendHello": hello, "Send": send, "Log": log} {
		t.Run(name, func(t *testing.T) {
			w := &partWriter{err: broken}
			c := protocol.New(strings.NewReader(""), w)
			for i, call := range []func(*protocol.Conn) error{first, hello, send, log} {
				if err := call(c); !errors.Is(err, broken) {
					t.Errorf("call %d: error = %v, want %v", i, err, broken)
				}
			}
			if w.calls != 1 {
				t.Errorf("%d writes, want 1", w.calls)
			}
		})
	}
}

func TestWriteErrorComesFirst(t *testing.T) {
	broken := errors.New("broken pipe")
	w := &brokenWriter{}
	c := protocol.New(strings.NewReader(""), w)
	for range 100 {
		if sent, err := c.Log("line"); !sent || err != nil {
			t.Fatalf("Log = %v, %v", sent, err)
		}
	}
	w.err = broken
	if err := c.SendHello(protocol.Hello{}); !errors.Is(err, broken) {
		t.Fatalf("SendHello error = %v, want %v", err, broken)
	}
	if sent, err := c.Log("over the limit"); sent || !errors.Is(err, broken) {
		t.Errorf("Log over the limit = %v, %v, want false, %v", sent, err, broken)
	}
	if err := c.SendHello(protocol.Hello{Values: []protocol.Entry{{ID: "a.b"}}}); !errors.Is(err, broken) {
		t.Errorf("SendHello with a bad id: error = %v, want %v", err, broken)
	}
	if err := c.Send([]protocol.Value{{ID: "ship", Picture: strings.Repeat("x", 70_000)}}, nil); !errors.Is(err, broken) {
		t.Errorf("Send with a long line: error = %v, want %v", err, broken)
	}
	if err := c.Send(nil, nil); !errors.Is(err, broken) {
		t.Errorf("Send of nothing: error = %v, want %v", err, broken)
	}
}

func TestRefusedMessageIsNotFinal(t *testing.T) {
	c, w := sender()
	if err := c.SendHello(protocol.Hello{Values: []protocol.Entry{{ID: "a.b"}}}); !errors.Is(err, protocol.ErrBadID) {
		t.Errorf("error = %v, want ErrBadID", err)
	}
	if err := c.Send([]protocol.Value{{ID: "ship", Picture: strings.Repeat("x", 70_000)}}, nil); !errors.Is(err, protocol.ErrLineTooLong) {
		t.Errorf("error = %v, want ErrLineTooLong", err)
	}
	if err := c.Send(nil, []protocol.Signal{{ID: "gear", On: true}}); err != nil {
		t.Errorf("Send after refused messages: %v", err)
	}
	wantWrites(t, w, `{"signal":{"id":"gear","on":true}}`+"\n")
}

func TestLogLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, w := sender()
		log := func(line string, want bool) {
			t.Helper()
			if sent, err := c.Log(line); sent != want || err != nil {
				t.Fatalf("Log(%q) = %v, %v, want %v, nil", line, sent, err, want)
			}
		}
		for i := range 100 {
			log(fmt.Sprint("line ", i), true)
		}
		log("too many", false)
		if len(*w) != 100 {
			t.Fatalf("%d lines written, want 100", len(*w))
		}

		time.Sleep(10 * time.Second)
		*w = nil
		log("back again", true)
		wantWrites(t, w, `{"log":"dropped 1 log lines"}`+"\n"+`{"log":"back again"}`+"\n")

		*w = nil
		for i := range 98 {
			log(fmt.Sprint("line ", i), true)
		}
		log("too many", false)
		if len(*w) != 98 {
			t.Errorf("%d lines written, want 98", len(*w))
		}
	})
}

func TestLogLimitRolls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := sender()
		count := func(calls int) (sent int) {
			for range calls {
				ok, err := c.Log("line")
				if err != nil {
					t.Fatal(err)
				}
				if ok {
					sent++
				}
			}
			return sent
		}
		if got := count(40); got != 40 {
			t.Fatalf("at 0 s: %d sent, want 40", got)
		}
		time.Sleep(9 * time.Second)
		if got := count(100); got != 60 {
			t.Errorf("at 9 s: %d sent, want 60", got)
		}
		time.Sleep(time.Second)
		if got := count(100); got != 39 {
			t.Errorf("at 10 s: %d sent, want 39", got)
		}
	})
}

func TestLogNeedsTwoPlacesAfterADrop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, w := sender()
		log := func(want bool) {
			t.Helper()
			if sent, err := c.Log("line"); sent != want || err != nil {
				t.Fatalf("Log = %v, %v, want %v, nil", sent, err, want)
			}
		}
		log(true)
		time.Sleep(time.Second)
		for range 99 {
			log(true)
		}
		log(false)
		time.Sleep(9 * time.Second)
		log(false)
		time.Sleep(time.Second)
		*w = nil
		log(true)
		wantWrites(t, w, `{"log":"dropped 2 log lines"}`+"\n"+`{"log":"line"}`+"\n")
	})
}

type slowFirstWrite struct{ wait time.Duration }

func (w *slowFirstWrite) Write(p []byte) (int, error) {
	time.Sleep(w.wait)
	w.wait = 0
	return len(p), nil
}

func TestLogLimitCountsFromTheEndOfABlockedWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := protocol.New(strings.NewReader(""), &slowFirstWrite{wait: 9 * time.Second})
		log := func(want bool) {
			t.Helper()
			if sent, err := c.Log("line"); sent != want || err != nil {
				t.Fatalf("Log = %v, %v, want %v, nil", sent, err, want)
			}
		}
		log(true)
		for range 99 {
			log(true)
		}
		time.Sleep(10*time.Second - time.Nanosecond)
		log(false)
		time.Sleep(time.Nanosecond)
		log(true)
	})
}

func TestNextReadsCommanderMessages(t *testing.T) {
	c := receiver(`{"hello": {"commander": "v0.2.0", "protocol": 1}}

{"action": {"id": "gear"}}
{"pressed": {"value": "shields", "button": "displaypad/Star Citizen/4"}}
{"later":{}}
`)
	wantMessage(t, c, protocol.Message{Hello: &protocol.CommanderHello{Commander: "v0.2.0", Protocol: 1}})
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "gear"}})
	wantMessage(t, c, protocol.Message{Pressed: &protocol.Press{Value: "shields", Button: "displaypad/Star Citizen/4"}})
	wantMessage(t, c, protocol.Message{Unknown: "later"})
	wantNextError(t, c, io.EOF)
	wantNextError(t, c, io.EOF)
}

func TestNextReadsTheFeatures(t *testing.T) {
	for body, want := range map[string][]string{
		`"features":["confirm","later"]`:       {"confirm", "later"},
		`"features":[]`:                        nil,
		`"features":null`:                      nil,
		`"features":"confirm"`:                 nil,
		`"features":true`:                      nil,
		`"features":{"confirm":true}`:          nil,
		`"features":[["confirm"],null,5]`:      nil,
		`"features":[{"id":"x"},"confirm"]`:    {"confirm"},
		`"features":["confirm",1e400]`:         {"confirm"},
		`"FEATURES":["confirm"]`:               nil,
		`"features":[],"Features":["confirm"]`: nil,
	} {
		t.Run(body, func(t *testing.T) {
			c := receiver(`{"hello":{"commander":"v0.3.0","protocol":1,` + body + "}}\n")
			m, err := c.Next()
			if err != nil {
				t.Fatal(err)
			}
			if m.Hello.Commander != "v0.3.0" || !slices.Equal(m.Hello.Features, want) {
				t.Errorf("got %+v, want the features %q", *m.Hello, want)
			}
		})
	}
}

func TestNextReadsReleased(t *testing.T) {
	c := receiver(`{"released":{"value":"shields","button":"displaypad/Desktop/0"}}` + "\r\n")
	wantMessage(t, c, protocol.Message{Released: &protocol.Press{Value: "shields", Button: "displaypad/Desktop/0"}})
}

func TestNextBadLine(t *testing.T) {
	for _, line := range []string{
		`not json`,
		`5`,
		`null`,
		`[]`,
		`{}`,
		`{"":{}}`,
		`{"action":{"id":"gear"}`,
		`{"action":{"id":"gear"}} {"action":{"id":"gear"}}`,
		`{"action":{"id":"gear"},"later":{}}`,
		`{"action":"gear"}`,
		`{"action":{"id":5}}`,
		`{"action":null}`,
		`{"pressed":[]}`,
		`{"released":null}`,
		`{"hello":{"commander":"v0.2.0","protocol":"1"}}`,
	} {
		t.Run(line, func(t *testing.T) {
			c := receiver(line + "\n" + `{"action":{"id":"next"}}` + "\n")
			wantNextError(t, c, protocol.ErrBadLine)
			wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "next"}})
		})
	}
}

func TestNextSkipsHugeLine(t *testing.T) {
	c := receiver(strings.Repeat("x", 70_000) + "\n" + `{"action":{"id":"gear"}}` + "\n")
	wantNextError(t, c, protocol.ErrBadLine)
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "gear"}})
	wantNextError(t, c, io.EOF)
}

func TestNextHugeLastLine(t *testing.T) {
	c := receiver(strings.Repeat("x", 70_000))
	wantNextError(t, c, protocol.ErrBadLine)
	wantNextError(t, c, io.EOF)
}

func TestNextLimitHoldsForALargerBufioReader(t *testing.T) {
	line := `{"action":{"id":"gear"}}` + strings.Repeat(" ", 70_000) + "\n"
	larger := bufio.NewReaderSize(strings.NewReader(line), 2*protocol.MaxLine)
	wantNextError(t, protocol.New(larger, io.Discard), protocol.ErrBadLine)
}

func TestNextLongestLine(t *testing.T) {
	action := `{"action":{"id":"gear"}}`
	pad := strings.Repeat(" ", protocol.MaxLine-len(action)-1)
	c := receiver(action + pad + "\n" + action + pad + " \n")
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "gear"}})
	wantNextError(t, c, protocol.ErrBadLine)
	wantNextError(t, c, io.EOF)
}

func TestNextReadErrorIsFinal(t *testing.T) {
	broken := errors.New("broken pipe")
	c := protocol.New(io.MultiReader(
		strings.NewReader(`{"action":{"id":"gear"}}`+"\n"+`{"action":`),
		&errorOnce{err: broken, then: strings.NewReader(`{"id":"gear"}}` + "\n")},
	), io.Discard)
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "gear"}})
	wantNextError(t, c, broken)
	wantNextError(t, c, broken)
}

func TestNextReadErrorInHugeLineIsFinal(t *testing.T) {
	broken := errors.New("broken pipe")
	c := protocol.New(io.MultiReader(
		strings.NewReader(strings.Repeat("x", 70_000)),
		&errorOnce{err: broken, then: strings.NewReader("\n" + `{"action":{"id":"gear"}}` + "\n")},
	), io.Discard)
	wantNextError(t, c, protocol.ErrBadLine)
	wantNextError(t, c, broken)
	wantNextError(t, c, broken)
}

type errorOnce struct {
	err  error
	then io.Reader
}

func (r *errorOnce) Read(p []byte) (int, error) {
	if err := r.err; err != nil {
		r.err = nil
		return 0, err
	}
	return r.then.Read(p)
}

func TestNextLastLineWithoutNewline(t *testing.T) {
	c := receiver(`{"action":{"id":"gear"}}`)
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "gear"}})
	wantNextError(t, c, io.EOF)
}

func TestNextReadsLinesInPieces(t *testing.T) {
	c := protocol.New(iotest.OneByteReader(strings.NewReader(
		`{"action":{"id":"gear"}}`+"\n"+`{"action":{"id":"lights"}}`+"\n")), io.Discard)
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "gear"}})
	wantMessage(t, c, protocol.Message{Action: &protocol.ActionCall{ID: "lights"}})
	wantNextError(t, c, io.EOF)
}

func TestConcurrentSendsKeepLinesWhole(t *testing.T) {
	const senders, sends = 8, 1000
	var out bytes.Buffer
	c := protocol.New(strings.NewReader(""), &out)
	var wg sync.WaitGroup
	for range senders {
		wg.Go(func() {
			for range sends {
				err := c.Send([]protocol.Value{{ID: "fuel", Text: "80%"}}, []protocol.Signal{{ID: "gear", On: true}})
				if err != nil {
					t.Error(err)
					return
				}
				if _, err := c.Log("sent"); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()

	count := map[string]int{}
	for line := range strings.Lines(out.String()) {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		for key := range m {
			count[key]++
		}
	}
	if count["value"] != senders*sends || count["signal"] != senders*sends {
		t.Errorf("%d values and %d signals written, want %d of each", count["value"], count["signal"], senders*sends)
	}
}

func FuzzNext(f *testing.F) {
	for _, seed := range []string{
		"",
		"\n\r\n",
		`{"hello":{"commander":"v0.2.0","protocol":1}}` + "\n",
		`{"action":{"id":"gear"}}`,
		`{"pressed":{"value":"a","button":"b"}}` + "\n" + `{"released":{"value":"a","button":"b"}}` + "\n",
		`{"later":{}}` + "\n" + `{"":1}` + "\nnull\n",
		`{"action":null}` + "\n",
		strings.Repeat("x", 70_000) + "\n{}",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		c := protocol.New(bytes.NewReader(input), io.Discard)
		for range len(input) + 1 {
			m, err := c.Next()
			if errors.Is(err, io.EOF) {
				return
			}
			set := 0
			for _, is := range []bool{m.Hello != nil, m.Pressed != nil, m.Released != nil, m.Action != nil, m.Unknown != ""} {
				if is {
					set++
				}
			}
			switch {
			case err == nil && set != 1:
				t.Fatalf("%d fields set, want one: %s", set, asJSON(m))
			case err != nil && !errors.Is(err, protocol.ErrBadLine):
				t.Fatalf("unexpected error: %v", err)
			case err != nil && set != 0:
				t.Fatalf("a message with an error: %s", asJSON(m))
			}
		}
		t.Fatalf("no io.EOF within %d calls", len(input)+1)
	})
}
