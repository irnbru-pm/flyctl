//go:build unix

package irnbru

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"syscall"
	"testing"
)

func TestSessionLifecycle(t *testing.T) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	store.fd = os.NewFile(uintptr(pair[0]), "fixture worker")
	peer := os.NewFile(uintptr(pair[1]), "fixture helper")
	defer peer.Close()
	defer store.fd.Close()
	fixture := "fo1_fixture"
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for _, step := range []struct{ op, expected, value, response string }{
			{"save", "", "fo1_fixture", `{"ok":true,"value":null}`},
			{"save", fixture, "rotated", `{"ok":false,"error":"denied"}`},
			{"delete", fixture, "", `{"ok":true,"value":null}`},
			{"use", "", "", `{"ok":true}`},
			{"use", "", "", `{"ok":true,"value":null}`},
		} {
			var n uint32
			if err := binary.Read(peer, binary.BigEndian, &n); err != nil {
				t.Error(err)
				return
			}
			data := make([]byte, n)
			if _, err := io.ReadFull(peer, data); err != nil {
				t.Error(err)
				return
			}
			var m message
			if err := json.Unmarshal(data, &m); err != nil {
				t.Error(err)
				return
			}
			expected := ""
			if m.Expected != nil {
				expected = *m.Expected
			}
			if m.Operation != step.op || m.Value != step.value || expected != step.expected {
				t.Error("incorrect credential operation or prior value")
			}
			if err := binary.Write(peer, binary.BigEndian, uint32(len(step.response))); err != nil {
				t.Error(err)
				return
			}
			if _, err := io.WriteString(peer, step.response); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	SelectCommand("flyctl auth login")
	if got, err := Read(); got != "" || err != nil {
		t.Fatal("login requested existing secret")
	}
	if err := Change("save", fixture); err != nil {
		t.Fatal(err)
	}
	if err := Change("save", "rotated"); err == nil {
		t.Fatal("rotation ignored denial")
	}
	if got, err := Read(); got != fixture || err != nil {
		t.Fatal("denial changed credential")
	}
	if err := Change("delete", ""); err != nil {
		t.Fatal(err)
	}
	store.loaded = false
	SelectCommand("flyctl status")
	if _, err := Read(); err == nil {
		t.Fatal("malformed success accepted as logged out")
	}
	if got, err := Read(); got != "" || err != nil {
		t.Fatal("expected missing credential")
	}
	<-finished
}
