package protocol

import (
	"errors"
	"strings"
)

const Version = 1

const (
	MaxText     = 64
	MaxWarning  = 200
	MaxExamples = 20
	MaxReason   = 200
	MaxLogText  = 200
	MaxLine     = 64 * 1024
)

var (
	ErrBadLine     = errors.New("protocol: not a message")
	ErrBadID       = errors.New("protocol: invalid or duplicate id")
	ErrLineTooLong = errors.New("protocol: line too long")
)

type Entry struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Group    string   `json:"group,omitempty"`
	Examples []string `json:"example,omitempty"`
	Set      string   `json:"set,omitempty"`
	Choice   string   `json:"choice,omitempty"`
	Relative bool     `json:"relative,omitempty"`
	Confirm  bool     `json:"confirm,omitempty"`
	Warning  string   `json:"warning,omitempty"`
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
	Symbol  string
	Picture string
	Color   string
}

type Signal struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

type Failure struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"`
}

type CommanderHello struct {
	Commander string   `json:"commander"`
	Protocol  int      `json:"protocol"`
	Features  []string `json:"-"`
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
	const (
		allowed     = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
		maxIDLength = 64
	)
	return id != "" && len(id) <= maxIDLength && strings.Trim(id, allowed) == ""
}
