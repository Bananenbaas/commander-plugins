package list

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

type Plugin struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Repo        string    `json:"repo"`
	Description string    `json:"description"`
	Releases    []Release `json:"releases,omitempty"`
}

type Release struct {
	Version      string   `json:"version"`
	MinCommander string   `json:"min_commander"`
	Date         string   `json:"date"`
	Zip          string   `json:"zip"`
	Size         int64    `json:"size"`
	SHA256       string   `json:"sha256"`
	Changes      []string `json:"changes"`
}

func Parse(content []byte) ([]Plugin, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var plugins []Plugin
	if err := decoder.Decode(&plugins); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("there is text after the list")
	}
	if err := requireNothingHidden(content, plugins); err != nil {
		return nil, err
	}
	return plugins, nil
}

func requireNothingHidden(content []byte, plugins []Plugin) error {
	again, err := Format(plugins)
	if err != nil {
		return err
	}
	var written, read bytes.Buffer
	if err := errors.Join(json.Compact(&written, content), json.Compact(&read, again)); err != nil {
		return err
	}
	if !bytes.Equal(written.Bytes(), read.Bytes()) {
		return errors.New("a field is missing, empty, in another order, in the list twice or spelled with other capitals")
	}
	return nil
}

func Format(plugins []Plugin) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err := encoder.Encode(plugins)
	return out.Bytes(), err
}
