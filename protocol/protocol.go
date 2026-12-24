// Package protocol is the plugin's side of the protocol between Commander and
// its plugins: one JSON object per line, over the plugin's standard input and
// output. Commander describes the protocol in its docs/PLUGINS.md.
//
// A plugin makes one [Conn], says what it offers with [Conn.SendHello], reads
// with [Conn.Next] until that returns an error other than [ErrBadLine], and
// then ends: Commander closes the plugin's input when it wants it gone.
package protocol

import "errors"

// Version is the version of the protocol this package speaks. Commander stops
// a plugin that says another one.
const Version = 1

// The limits of the protocol. Text is cut here to keep lines short. What users
// see can be shorter still: Commander first takes out control characters,
// invalid UTF-8 and spaces at both ends, and then cuts.
const (
	// MaxText is the most characters in the text of a value and in a name.
	MaxText = 64
	// MaxLogText is the most characters in a log line.
	MaxLogText = 200
	// MaxLine is the most bytes in a line, its line end included. Commander
	// stops a plugin that writes a longer one.
	MaxLine = 64 * 1024
)

var (
	// ErrBadLine is returned by [Conn.Next] for a line that is not a message.
	// The lines after it can still be read. It never holds the line itself,
	// so it is safe to log.
	ErrBadLine = errors.New("protocol: not a message")
	// ErrBadID is returned by [Conn.SendHello] for an id that is not valid or
	// comes twice in one list. Commander would leave out such an entry with
	// only a line in its log, which is easy to miss. The error returned wraps
	// this one and names the id.
	ErrBadID = errors.New("protocol: invalid or duplicate id")
	// ErrLineTooLong is returned instead of writing a line over [MaxLine],
	// because Commander would stop the plugin for it.
	ErrLineTooLong = errors.New("protocol: line too long")
)

// Entry is one thing a plugin offers: the id the messages use, and the name
// users see. A name is cut at [MaxText] characters.
type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Hello says what the plugin offers. An id must be unique within its list; the
// same id may be in more than one list.
type Hello struct {
	// Protocol is filled in by [Conn.SendHello]; what the caller sets is not
	// used.
	Protocol int     `json:"protocol"`
	Values   []Entry `json:"values"`
	Actions  []Entry `json:"actions"`
	Signals  []Entry `json:"signals"`
}

// Value is the latest state of one of the plugin's values.
type Value struct {
	ID string
	// Text is cut at [MaxText] characters. An empty text clears the value.
	Text string
	// Picture is the path of a PNG in the plugin's folder. It takes the place
	// of the whole button, so Text is not sent along with it.
	Picture string
	// Color is "#rrggbb"; when empty the button keeps its own color.
	Color string
}

// Signal is one of the plugin's signals, on or off.
type Signal struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

// CommanderHello is the first message from Commander.
type CommanderHello struct {
	Commander string `json:"commander"` // Commander's own version, such as "v0.2.0"
	Protocol  int    `json:"protocol"`
}

// Press is a button that shows one of the plugin's values, pressed or let go.
// The fields can be empty, or name a value the plugin does not have: look the id
// up before using it.
type Press struct {
	Value  string `json:"value"`
	Button string `json:"button"` // <device>/<game profile>/<place>
}

// ActionCall asks the plugin to carry out one of its actions, once. The id can be
// empty or one the plugin does not have: look it up before using it.
type ActionCall struct {
	ID string `json:"id"`
}

// Message is one message from Commander. Exactly one field is set.
type Message struct {
	Hello    *CommanderHello
	Pressed  *Press
	Released *Press
	Action   *ActionCall
	// Unknown is the kind of a message this package does not know. A newer
	// Commander may send those, so a plugin should ignore them and go on.
	Unknown string
}

// ValidID tells whether id is 1 to 64 letters a to z, A to Z, digits, "-" and
// "_", as Commander asks of every id.
func ValidID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}
