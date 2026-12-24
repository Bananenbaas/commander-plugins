package protocol

import "errors"

const Version = 1

const (
	MaxText    = 64
	MaxLogText = 200
	MaxLine    = 64 * 1024
)

var (
	ErrBadLine     = errors.New("protocol: not a message")
	ErrBadID       = errors.New("protocol: invalid or duplicate id")
	ErrLineTooLong = errors.New("protocol: line too long")
)

type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Hello struct {
	Protocol int     `json:"protocol"`
	Values   []Entry `json:"values"`
	Actions  []Entry `json:"actions"`
	Signals  []Entry `json:"signals"`
}

type Value struct {
	ID      string
	Text    string
	Picture string
	Color   string
}

type Signal struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

type CommanderHello struct {
	Commander string `json:"commander"`
	Protocol  int    `json:"protocol"`
}

type Press struct {
	Value  string `json:"value"`
	Button string `json:"button"`
}

type ActionCall struct {
	ID string `json:"id"`
}

type Message struct {
	Hello    *CommanderHello
	Pressed  *Press
	Released *Press
	Action   *ActionCall
	Unknown  string
}

func ValidID(id string) bool {
	const maxIDLength = 64
	if len(id) < 1 || len(id) > maxIDLength {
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
