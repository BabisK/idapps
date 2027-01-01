package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// SuiteContext is available only inside a managed catalogue execution. Paths
// belong to this app's private installation; resource ownership stays outside
// the test process. Invoke takes only the selected app's argument tail.
type SuiteContext struct {
	App, WorkDir, HomeDir string
	Invocation            Invocation
	Candidate             Candidate
	manifest              managedManifest
	client                *http.Client
	mu                    sync.Mutex
	callbacks             map[string]func(context.Context, string, string) error
	sequence              int
}

var currentSuite atomic.Pointer[SuiteContext]

func CurrentSuite() (*SuiteContext, error) {
	s := currentSuite.Load()
	if s == nil {
		return nil, fmt.Errorf("catalogue context requires managed execution")
	}
	return s, nil
}

func newSuiteContext(m managedManifest) *SuiteContext {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", m.Socket)
	}, MaxConnsPerHost: 8}
	return &SuiteContext{App: m.App, WorkDir: m.WorkDir, HomeDir: m.HomeDir, Invocation: m.Plan.Invocation, Candidate: m.Plan.Candidate, manifest: m, client: &http.Client{Transport: tr}, callbacks: map[string]func(context.Context, string, string) error{}}
}

func (s *SuiteContext) request(ctx context.Context, path string, input, output any) (retErr error) {
	defer func() {
		if retErr != nil && path != "/error" && path != "/callback/next" {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = s.request(ctx, "/error", retErr.Error(), nil)
		}
	}()
	id, err := randomID()
	if err != nil {
		return err
	}
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	if len(data) > brokerBodyLimit {
		return fmt.Errorf("broker input exceeds limit")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://broker"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+s.manifest.Capability)
	r.Header.Set("X-IDApps-Request", id)
	r.Header.Set("X-IDApps-Plan", s.manifest.Plan.PlanID)
	r.Header.Set("X-IDApps-App", s.App)
	resp, err := s.client.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("broker HTTP %d", resp.StatusCode)
	}
	if output == nil {
		output = &operationReply{}
	}
	return decodeBroker(resp.Body, output)
}

func (s *SuiteContext) RegisterSecrets(ctx context.Context, secrets ...string) error {
	var out operationReply
	if err := s.request(ctx, "/secrets", secrets, &out); err != nil {
		return err
	}
	if out.Error != "" {
		return fmt.Errorf("%s", out.Error)
	}
	return nil
}

func (s *SuiteContext) Invoke(ctx context.Context, opt InvocationOptions) (Process, error) {
	var out operationReply
	if err := s.request(ctx, "/invoke", opt, &out); err != nil {
		return out.Process, err
	}
	if out.Error != "" {
		return out.Process, fmt.Errorf("%s", out.Error)
	}
	return out.Process, nil
}

// WaitForAppContainersRemoved waits for the selected app's service containers
// to disappear from Docker before another launcher start.
func (s *SuiteContext) WaitForAppContainersRemoved(ctx context.Context) error {
	return s.request(ctx, "/wait-for-app-containers-removed", struct{}{}, nil)
}

func (s *SuiteContext) StartFixture(ctx context.Context, spec FixtureSpec) (FixtureExecution, error) {
	f := wireFixture{Name: spec.Name, Image: spec.Image, BuildInputs: spec.BuildInputs, SeedInputs: spec.SeedInputs, Checksums: spec.Checksums, SeedChecksums: spec.SeedChecksums, Port: spec.Port, FixedLoopbackPort: spec.FixedLoopbackPort, ExportTarget: spec.ExportTarget, Env: spec.Env, Command: spec.Command, Redact: spec.Redact, Timeout: int64(spec.Timeout)}
	register := func(fn func(context.Context, string, string) error) (string, error) {
		id, err := randomID()
		if err != nil {
			return "", err
		}
		s.mu.Lock()
		s.callbacks[id] = fn
		s.mu.Unlock()
		return id, nil
	}
	var err error
	if spec.Seed != nil {
		f.Seed, err = register(func(ctx context.Context, endpoint, _ string) error { return spec.Seed(ctx, endpoint, spec.SeedInputs) })
		if err != nil {
			return FixtureExecution{}, err
		}
	}
	if spec.ReadyExport != nil {
		f.Ready, err = register(spec.ReadyExport)
	} else if spec.Ready != nil {
		f.Ready, err = register(func(ctx context.Context, endpoint, _ string) error { return spec.Ready(ctx, endpoint) })
	}
	if spec.Ready != nil || spec.ReadyExport != nil {
		if err != nil {
			return FixtureExecution{}, err
		}
	}
	defer func() { s.mu.Lock(); delete(s.callbacks, f.Seed); delete(s.callbacks, f.Ready); s.mu.Unlock() }()
	var out operationReply
	if err := s.request(ctx, "/fixture", f, &out); err != nil {
		return out.Fixture, err
	}
	if out.Error != "" {
		return out.Fixture, fmt.Errorf("%s", out.Error)
	}
	return out.Fixture, nil
}

func (s *SuiteContext) serveCallbacks(ctx context.Context) {
	for ctx.Err() == nil {
		var cb callbackRequest
		if err := s.request(ctx, "/callback/next", struct{}{}, &cb); err != nil {
			return
		}
		s.mu.Lock()
		fn := s.callbacks[cb.Callback]
		s.mu.Unlock()
		callbackCtx, cancel := context.WithDeadline(ctx, time.Unix(0, cb.Deadline))
		answer := make(chan error, 1)
		go func() {
			defer func() {
				if v := recover(); v != nil {
					answer <- fmt.Errorf("callback panic: %v", v)
				}
			}()
			if fn == nil {
				answer <- fmt.Errorf("unknown callback")
				return
			}
			answer <- fn(callbackCtx, cb.Endpoint, cb.ExportDir)
		}()
		var err error
		select {
		case err = <-answer:
		case <-callbackCtx.Done():
			err = callbackCtx.Err()
		}
		cancel()
		var out operationReply
		if e := s.request(ctx, "/callback/reply", callbackReply{ID: cb.ID, Error: errorText(err)}, &out); e != nil {
			return
		}
		if err != nil {
			return
		} // A hung callback must not create unbounded goroutines.
	}
}
