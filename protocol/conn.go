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

// Commander takes at most maxLogs log lines in each logWindow and drops the
// rest.
const (
	maxLogs   = 100
	logWindow = 10 * time.Second
)

// Conn is a plugin's connection to Commander. One goroutine may call
// [Conn.Next]; the methods that write are safe for concurrent use, also while
// Next waits.
//
// Writing blocks while Commander does not read, and a blocked call holds up all
// other calls that write. Neither those nor Next can be cancelled, so a plugin
// that ends must not wait for them without a limit.
//
// [ErrBadID] and [ErrLineTooLong] leave the Conn usable: nothing was written.
// Any other error from a method that writes is final and comes back on every
// later call that writes. Part of a line may be out by then, and Commander
// would read the next line as the rest of it.
type Conn struct {
	r       *bufio.Reader
	readErr error // the error that ended reading

	mu       sync.Mutex // guards everything below, and keeps lines whole
	w        io.Writer
	writeErr error              // the error that ended writing
	logTimes [maxLogs]time.Time // when the last log lines were sent, as a ring
	oldest   int                // the oldest of logTimes, and the next to replace
	dropped  int                // log lines dropped since the last one sent
}

// New returns a Conn that reads Commander's messages from r and writes the
// plugin's to w: in a plugin, os.Stdin and os.Stdout. Nothing else may write
// to w.
func New(r io.Reader, w io.Writer) *Conn {
	// The buffer is the limit for a line, see readLine. NewReaderSize would
	// use a larger bufio.Reader as it is, so r is wrapped to hide its type.
	return &Conn{r: bufio.NewReaderSize(struct{ io.Reader }{r}, MaxLine), w: w}
}

// Next waits for the next message. Empty lines are skipped.
//
// It returns [ErrBadLine] for a line that is not a JSON object with one key,
// for a message it knows with content of the wrong type, and once for a line
// over [MaxLine]; the caller can go on with the next line. Any other error is
// final and comes back on every later call. [io.EOF] means that Commander
// closed the plugin's input: the plugin has 2 seconds to end by itself.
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

// readLine returns the next line, valid until the next call. The last line
// needs no line end.
func (c *Conn) readLine() ([]byte, error) {
	if c.readErr != nil {
		return nil, c.readErr
	}
	line, err := c.r.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		for err == bufio.ErrBufferFull {
			_, err = c.r.ReadSlice('\n')
		}
		c.readErr = err
		return nil, ErrBadLine
	}
	c.readErr = err
	if err == io.EOF && len(line) > 0 {
		return line, nil
	}
	return line, err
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
			m.Hello, err = decode[CommanderHello](body)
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

func decode[T any](body json.RawMessage) (*T, error) {
	// A null leaves the pointer nil, where it would pass as an empty T.
	var v *T
	if json.Unmarshal(body, &v) != nil || v == nil {
		return nil, ErrBadLine
	}
	return v, nil
}

// SendHello tells Commander what the plugin offers. It must be the first thing
// a plugin sends. A later hello replaces the lists, and Commander then forgets
// the values and signals that are no longer in them.
//
// It returns [ErrBadID] for an id that is not valid or comes twice in one
// list, and [ErrLineTooLong] when the lists do not fit in one line; nothing is
// written then.
func (c *Conn) SendHello(h Hello) error {
	h.Protocol = Version
	for _, list := range []struct {
		kind    string
		entries *[]Entry
	}{{"value", &h.Values}, {"action", &h.Actions}, {"signal", &h.Signals}} {
		// A new list keeps the caller's as it is, and makes an empty one [],
		// where a nil list would be written as null.
		entries := make([]Entry, 0, len(*list.entries))
		seen := map[string]bool{}
		for _, e := range *list.entries {
			if !ValidID(e.ID) || seen[e.ID] {
				return c.write(&lines{err: fmt.Errorf("%w: %s %q", ErrBadID, list.kind, e.ID)})
			}
			seen[e.ID] = true
			entries = append(entries, Entry{ID: e.ID, Name: cut(e.Name, MaxText)})
		}
		*list.entries = entries
	}
	var out lines
	out.add("hello", h)
	return c.write(&out)
}

// valueBody is a Value on the wire. Text is a pointer because there an empty
// text and no text differ: an empty one clears the value, and Commander
// ignores a value that has neither text nor picture.
type valueBody struct {
	ID      string  `json:"id"`
	Text    *string `json:"text,omitempty"`
	Picture string  `json:"picture,omitempty"`
	Color   string  `json:"color,omitempty"`
}

// Send sends the latest state of signals and values. The signals go first,
// because lights should follow the game without waiting for the values. All
// lines go out in one write, so that Commander gets them together.
//
// The ids must be in the hello already sent. Send does not check that; Commander
// ignores any other id and logs it once.
//
// It returns [ErrLineTooLong] when one of the lines is over [MaxLine]; then
// none of them is written.
func (c *Conn) Send(values []Value, signals []Signal) error {
	var out lines
	for _, s := range signals {
		out.add("signal", s)
	}
	for _, v := range values {
		body := valueBody{ID: v.ID, Picture: v.Picture, Color: v.Color}
		if v.Picture == "" {
			text := cut(v.Text, MaxText)
			body.Text = &text
		}
		out.add("value", body)
	}
	return c.write(&out)
}

// Log writes a line to Commander's log, cut at [MaxLogText] characters.
//
// Commander takes 100 log lines per 10 seconds. A line over that limit is
// dropped here, and sent is false with no error. The next line that does get
// through is preceded by one that says how many were dropped.
func (c *Conn) Log(line string) (sent bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.writeErr != nil {
		return false, c.writeErr
	}

	var out lines
	places := 1
	if c.dropped > 0 {
		out.add("log", fmt.Sprintf("dropped %d log lines", c.dropped))
		places = 2 // Commander counts that line as well
	}
	out.add("log", cut(line, MaxLogText))

	// There is room when the oldest times, as many as there are places
	// needed, are out of the window. The last of them is the most recent.
	now := time.Now()
	if now.Sub(c.logTimes[(c.oldest+places-1)%maxLogs]) < logWindow {
		c.dropped++
		return false, nil
	}
	if err := c.writeLocked(&out); err != nil {
		return false, err
	}
	for range places {
		c.logTimes[c.oldest] = now
		c.oldest = (c.oldest + 1) % maxLogs
	}
	c.dropped = 0
	return true, nil
}

func (c *Conn) write(out *lines) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeLocked(out)
}

// writeLocked writes out, or returns why it cannot be written. An earlier write
// error goes before what is wrong with out itself.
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

// lines collects messages for one write, and keeps the first error.
type lines struct {
	buf bytes.Buffer
	err error
}

func (l *lines) add(kind string, body any) {
	if l.err != nil {
		return
	}
	start := l.buf.Len()
	enc := json.NewEncoder(&l.buf) // ends each message with a line end
	enc.SetEscapeHTML(false)
	if l.err = enc.Encode(map[string]any{kind: body}); l.err != nil {
		return
	}
	if l.buf.Len()-start > MaxLine {
		l.err = ErrLineTooLong
	}
}

// cut returns the first limit characters of s.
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
