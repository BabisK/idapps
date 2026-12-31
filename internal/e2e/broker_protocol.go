package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

// Bodies stream over a private Unix HTTP connection. No individual read buffer
// grows with a fixture input, and the total decoded message has a hard ceiling.
const brokerBodyLimit = 16 << 20
const brokerRequestLimit = 4096

func decodeBroker(r io.Reader, target any) error {
	b, err := io.ReadAll(io.LimitReader(r, brokerBodyLimit+1))
	if err != nil {
		return err
	}
	if len(b) > brokerBodyLimit || !utf8.Valid(b) {
		return fmt.Errorf("invalid or oversized broker body")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if err := checkValue(d); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing broker data")
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(target)
}

type managedManifest struct {
	Plan                                              Plan
	App, Socket, Capability, WorkDir, HomeDir, Report string
}

type wireFixture struct {
	Name, Image              string
	BuildInputs, SeedInputs  map[string][]byte
	Checksums, SeedChecksums map[string]string
	Port                     string
	FixedLoopbackPort        bool
	ExportTarget             string
	Env, Command, Redact     []string
	Timeout                  int64
	Seed, Ready              string
}

type callbackRequest struct {
	ID, Callback, Endpoint, ExportDir string
	Deadline                          int64
}
type callbackReply struct{ ID, Error string }
type operationReply struct {
	Error   string
	Process Process
	Fixture FixtureExecution
}
