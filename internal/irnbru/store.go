// Package irnbru connects the signed flyctl worker to its parent. Only the
// installed launcher has the code identity accepted by the credential helper.
package irnbru

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
)

var Enabled bool

// Command mode is selected from Cobra's resolved path before starting tasks.
var needsSession bool
var commandPath string

func SelectCommand(path string) {
	commandPath = path
	switch path {
	case "flyctl", "flyctl auth login", "flyctl auth signup", "flyctl version", "flyctl platform status", "flyctl agent ping", "flyctl agent stop", "flyctl agent run", "flyctl mcp list", "flyctl mcp inspect", "flyctl mcp migrate", "flyctl mcp proxy", "flyctl mcp wrap":
		needsSession = false
	default:
		needsSession = true
		for _, group := range []string{"docs", "jobs", "settings", "completion"} {
			if path == "flyctl "+group || strings.HasPrefix(path, "flyctl "+group+" ") {
				needsSession = false
				break
			}
		}
	}
}
func NeedsSession() bool { return needsSession }

var store struct {
	sync.Mutex
	fd     *os.File
	loaded bool
	token  string
}

type message struct {
	Command   string  `json:"command,omitempty"`
	App       string  `json:"app,omitempty"`
	Operation string  `json:"op"`
	Expected  *string `json:"expected"`
	Value     string  `json:"value,omitempty"`
}

func exchange(m message) (string, error) {
	m.Command = commandPath
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	if err = binary.Write(store.fd, binary.BigEndian, uint32(len(b))); err != nil {
		return "", err
	}
	if _, err = store.fd.Write(b); err != nil {
		return "", err
	}
	var size uint32
	if err = binary.Read(store.fd, binary.BigEndian, &size); err != nil {
		return "", err
	}
	if size == 0 || size > 262144 {
		return "", errors.New("invalid IrnBru response length")
	}
	b = make([]byte, size)
	if _, err = io.ReadFull(store.fd, b); err != nil {
		return "", err
	}
	var r struct {
		OK    bool
		Value json.RawMessage
		Error string
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return "", err
	}
	if !r.OK {
		return "", errors.New("IrnBru denied credential access: " + r.Error)
	}
	var value string
	if len(r.Value) == 0 || json.Unmarshal(r.Value, &value) != nil {
		return "", errors.New("invalid IrnBru credential response")
	}
	return value, nil
}

func Read() (string, error) {
	store.Lock()
	defer store.Unlock()
	if !store.loaded && !needsSession {
		return "", nil
	}
	if !store.loaded {
		v, err := exchange(message{Operation: "use"})
		if err != nil {
			return "", err
		}
		store.token = v
		store.loaded = true
	}
	return store.token, nil
}

func Change(op, value string) error {
	store.Lock()
	defer store.Unlock()
	if !store.loaded && (op != "save" || needsSession) {
		return errors.New("Fly credential state was not loaded")
	}
	m := message{Operation: op, Value: value}
	if store.token != "" {
		m.Expected = &store.token
	}
	if _, err := exchange(m); err != nil {
		return err
	}
	store.loaded = true
	store.token = value
	return nil
}

func ForgetLegacy(app string) error {
	_, err := exchange(message{Operation: "delete", App: app})
	return err
}
