package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	maxLogs   = 100
	logWindow = 10 * time.Second
)

type Conn struct {
	r       *bufio.Reader
	readErr error

	writeMu  sync.Mutex
	w        io.Writer
	writeErr error
	logTimes [maxLogs]time.Time
	oldest   int
	dropped  int
}

type readerWithoutBuffer struct{ io.Reader }

func New(r io.Reader, w io.Writer) *Conn {
	return &Conn{r: bufio.NewReaderSize(readerWithoutBuffer{r}, MaxLine), w: w}
}

func (c *Conn) Next() (Message, error) {
	for {
		line, err := c.readLine()
		if err != nil {
			return Message{}, err
		}
		if line = bytes.Trim(line, " \t\r\n"); len(line) > 0 {
			return parse(line)
		}
	}
}

func (c *Conn) readLine() ([]byte, error) {
	if c.readErr != nil {
		return nil, c.readErr
	}
	line, err := c.r.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		c.readErr = c.skipRestOfLine()
		return nil, ErrBadLine
	}
	c.readErr = err
	if err == io.EOF && len(line) > 0 {
		return line, nil
	}
	return line, err
}

func (c *Conn) skipRestOfLine() error {
	for {
		if _, err := c.r.ReadSlice('\n'); err != bufio.ErrBufferFull {
			return err
		}
	}
}

func parse(line []byte) (Message, error) {
	var object map[string]json.RawMessage
	if json.Unmarshal(line, &object) != nil || len(object) != 1 {
		return Message{}, ErrBadLine
	}
	var m Message
	var err error
	for kind, body := range object {
		switch kind {
		case "":
			err = ErrBadLine
		case "hello":
			if m.Hello, err = decode[CommanderHello](body); err == nil {
				m.Hello.Features = featuresIn(body)
			}
		case "pressed":
			m.Pressed, err = decode[Press](body)
		case "released":
			m.Released, err = decode[Press](body)
		case "action":
			m.Action, err = decode[ActionCall](body)
		default:
			m.Unknown = kind
		}
	}
	if err != nil {
		return Message{}, err
	}
	return m, nil
}

func featuresIn(hello json.RawMessage) []string {
	var fields map[string]json.RawMessage
	var list []json.RawMessage
	if json.Unmarshal(hello, &fields) != nil || json.Unmarshal(fields["features"], &list) != nil {
		return nil
	}
	var features []string
	for _, item := range list {
		var name *string
		if json.Unmarshal(item, &name) == nil && name != nil {
			features = append(features, *name)
		}
	}
	return features
}

func decode[T any](body json.RawMessage) (*T, error) {
	var v *T
	if json.Unmarshal(body, &v) != nil || v == nil {
		return nil, ErrBadLine
	}
	return v, nil
}

func (c *Conn) SendHello(h Hello) error {
	h.Protocol = Version
	for _, list := range []struct {
		kind    string
		entries *[]Entry
	}{{"value", &h.Values}, {"action", &h.Actions}, {"signal", &h.Signals}} {
		entries := make([]Entry, 0, len(*list.entries))
		seen := map[string]bool{}
		for _, e := range *list.entries {
			if !ValidID(e.ID) || seen[e.ID] {
				return c.write(&lines{err: fmt.Errorf("%w: %s %q", ErrBadID, list.kind, e.ID)})
			}
			seen[e.ID] = true
			entries = append(entries, withinLimits(e))
		}
		*list.entries = entries
	}
	var out lines
	out.add("hello", h)
	return c.write(&out)
}

func withinLimits(e Entry) Entry {
	e.Name, e.Group = cut(e.Name, MaxText), cut(e.Group, MaxText)
	e.Set, e.Choice = cut(e.Set, MaxText), cut(e.Choice, MaxText)
	e.Warning = cut(e.Warning, MaxWarning)
	examples := make([]string, 0, MaxExamples)
	for _, example := range e.Examples[:min(len(e.Examples), MaxExamples)] {
		examples = append(examples, cut(example, MaxText))
	}
	e.Examples = examples
	return e
}

type valueBody struct {
	ID      string  `json:"id"`
	Text    *string `json:"text,omitempty"`
	Symbol  string  `json:"symbol,omitempty"`
	Picture string  `json:"picture,omitempty"`
	Color   string  `json:"color,omitempty"`
}

func (c *Conn) Send(values []Value, signals []Signal) error {
	var out lines
	for _, s := range signals {
		out.add("signal", s)
	}
	for _, v := range values {
		body := valueBody{ID: v.ID, Picture: v.Picture, Color: v.Color}
		if v.Picture == "" {
			text := cut(v.Text, MaxText)
			body.Text, body.Symbol = &text, v.Symbol
		}
		out.add("value", body)
	}
	return c.write(&out)
}

func (c *Conn) Fail(f Failure) error {
	if !ValidID(f.ID) {
		return fmt.Errorf("%w: failed action %q", ErrBadID, cut(f.ID, MaxText))
	}
	f.Reason = cut(f.Reason, MaxReason)
	var out lines
	out.add("failed", f)
	return c.write(&out)
}

func (c *Conn) Log(line string) (sent bool, err error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeErr != nil {
		return false, c.writeErr
	}

	var out lines
	linesToWrite := 1
	if c.dropped > 0 {
		out.add("log", fmt.Sprintf("dropped %d log lines", c.dropped))
		linesToWrite = 2
	}
	out.add("log", cut(line, MaxLogText))

	newestToReplace := c.logTimes[(c.oldest+linesToWrite-1)%maxLogs]
	if time.Since(newestToReplace) < logWindow {
		c.dropped++
		return false, nil
	}
	if err := c.writeLocked(&out); err != nil {
		return false, err
	}
	writtenAt := time.Now()
	for range linesToWrite {
		c.logTimes[c.oldest] = writtenAt
		c.oldest = (c.oldest + 1) % maxLogs
	}
	c.dropped = 0
	return true, nil
}

func (c *Conn) write(out *lines) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeLocked(out)
}

func (c *Conn) writeLocked(out *lines) error {
	if c.writeErr != nil {
		return c.writeErr
	}
	if out.err != nil {
		return out.err
	}
	if out.buf.Len() == 0 {
		return nil
	}
	_, c.writeErr = c.w.Write(out.buf.Bytes())
	return c.writeErr
}

type lines struct {
	buf bytes.Buffer
	err error
}

func (l *lines) add(kind string, body any) {
	if l.err != nil {
		return
	}
	start := l.buf.Len()
	enc := json.NewEncoder(&l.buf)
	enc.SetEscapeHTML(false)
	if l.err = enc.Encode(map[string]any{kind: body}); l.err != nil {
		return
	}
	if l.buf.Len()-start > MaxLine {
		l.err = ErrLineTooLong
	}
}

func cut(s string, limit int) string {
	n := 0
	for i := range s {
		if n == limit {
			return s[:i]
		}
		n++
	}
	return s
}
