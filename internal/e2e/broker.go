package e2e

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// executionBroker keeps acquisition and evidence in the supervising process.
// Child code only receives a scoped capability, never the Session or Checkout.
type executionBroker struct {
	manifest  managedManifest
	checkout  *Checkout
	session   *Session
	ctx       context.Context
	cancel    context.CancelFunc
	server    *http.Server
	dir       string
	mu        sync.Mutex
	seen      map[string]bool
	pending   map[string]chan callbackReply
	callbacks chan callbackRequest
	secrets   []string
	result    *AppResult
	attempts  []attemptEvent
	handshake bool
	active    sync.WaitGroup
	closing   bool
	budget    time.Duration
	bytesRead int64
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func startExecutionBroker(ctx context.Context, c *Checkout, s *Session, p Plan, app string, result *AppResult, budget time.Duration) (*executionBroker, error) {
	dir, err := os.MkdirTemp("", "idapps-broker-")
	if err != nil {
		return nil, err
	}
	capability, err := randomID()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	b := &executionBroker{checkout: c, session: s, ctx: ctx, cancel: cancel, dir: dir, result: result, budget: budget,
		seen: map[string]bool{}, pending: map[string]chan callbackReply{}, callbacks: make(chan callbackRequest, 8)}
	b.manifest = managedManifest{Plan: p, App: app, Socket: filepath.Join(dir, "broker.sock"), Capability: capability, WorkDir: filepath.Join(s.State.Root, "work"), HomeDir: filepath.Join(s.State.Root, "home"), Report: filepath.Join(dir, "final.json")}
	if err := os.Mkdir(b.manifest.WorkDir, 0700); err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, err
	}
	l, err := net.Listen("unix", b.manifest.Socket)
	if err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, err
	}
	if err = os.Chmod(b.manifest.Socket, 0600); err != nil {
		l.Close()
		cancel()
		os.RemoveAll(dir)
		return nil, err
	}
	sem := make(chan struct{}, 8)
	b.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: budget, WriteTimeout: budget, MaxHeaderBytes: 8192, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		default:
			b.fail(fmt.Errorf("broker concurrency limit"))
			http.Error(w, "busy", 429)
			return
		}
		b.serve(w, r)
	})}
	go func() { _ = b.server.Serve(l) }()
	return b, nil
}

func (b *executionBroker) fail(err error) {
	if err == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.result.Job.Status = StatusFailed
	b.result.Job.Diagnostics = append(b.result.Job.Diagnostics, Diagnostic{Kind: DiagnosticExecution, Message: fixtureRedactor(b.secrets)(err.Error())})
}

func (b *executionBroker) close() {
	b.mu.Lock()
	b.closing = true
	b.mu.Unlock()
	b.cancel()
	_ = b.server.Close()
	b.active.Wait()
}

func (b *executionBroker) serve(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	id := r.Header.Get("X-IDApps-Request")
	valid := !b.closing && r.Method == http.MethodPost && r.ContentLength >= 0 && r.ContentLength <= brokerBodyLimit && b.bytesRead+r.ContentLength <= 64<<20 && hex32.MatchString(id) && !b.seen[id] && len(b.seen) < brokerRequestLimit &&
		r.Header.Get("Authorization") == "Bearer "+b.manifest.Capability && r.Header.Get("X-IDApps-Plan") == b.manifest.Plan.PlanID && r.Header.Get("X-IDApps-App") == b.manifest.App
	if valid {
		b.seen[id] = true
		b.bytesRead += r.ContentLength
		b.active.Add(1)
	}
	b.mu.Unlock()
	if !valid {
		b.fail(fmt.Errorf("invalid, duplicate or unauthenticated broker request"))
		http.Error(w, "invalid request", 403)
		return
	}
	defer b.active.Done()
	ctx, cancel := context.WithTimeout(b.ctx, b.budget)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	var out any = struct{}{}
	err := func() error {
		switch r.URL.Path {
		case "/hello":
			var m managedManifest
			if err := decodeBroker(r.Body, &m); err != nil {
				return err
			}
			if m.Plan.PlanID != b.manifest.Plan.PlanID || m.Plan.Invocation != b.manifest.Plan.Invocation || m.Plan.Candidate != b.manifest.Plan.Candidate || m.App != b.manifest.App || m.Capability != b.manifest.Capability {
				return fmt.Errorf("managed identity mismatch")
			}
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.handshake {
				return fmt.Errorf("duplicate handshake")
			}
			b.handshake = true
		case "/callback/next":
			select {
			case cb := <-b.callbacks:
				out = cb
			case <-ctx.Done():
				return ctx.Err()
			}
		case "/callback/reply":
			var reply callbackReply
			if err := decodeBroker(r.Body, &reply); err != nil {
				return err
			}
			b.mu.Lock()
			ch, ok := b.pending[reply.ID]
			if ok {
				delete(b.pending, reply.ID)
			}
			b.mu.Unlock()
			if !ok {
				return fmt.Errorf("unknown or duplicate callback reply")
			}
			ch <- reply
		default:
			b.mu.Lock()
			ready := b.handshake
			b.mu.Unlock()
			if !ready {
				return fmt.Errorf("missing handshake")
			}
			switch r.URL.Path {
			case "/error":
				var message string
				if err := decodeBroker(r.Body, &message); err != nil {
					return err
				}
				return fmt.Errorf("child operation: %s", message)
			case "/secrets":
				var secrets []string
				if err := decodeBroker(r.Body, &secrets); err != nil {
					return err
				}
				return b.addSecrets(secrets)
			case "/wait-for-app-containers-removed":
                return b.session.waitForAppContainersRemoved(ctx, b.manifest.App)
			case "/invoke":
				var opt InvocationOptions
				if err := decodeBroker(r.Body, &opt); err != nil {
					return err
				}
				if opt.State != nil {
					return fmt.Errorf("child cannot select isolation")
				}
				if opt.Timeout <= 0 || opt.Timeout > b.budget {
					return fmt.Errorf("invalid operation timeout")
				}
				if err := b.addSecrets(opt.Redact); err != nil {
					return err
				}
				opt.Args = append([]string{b.manifest.App}, opt.Args...)
				opt.State = b.session.State
				if opt.Dir == "" {
					opt.Dir = b.manifest.WorkDir
				}
				opt.Redact = b.knownSecrets()
				p, observations, err := b.checkout.InvokeSession(ctx, b.session, opt)
				b.mu.Lock()
				if p.Argv != nil {
					b.result.Processes = append(b.result.Processes, p)
				}
				for _, o := range observations {
					if o.Image.Declared != "" {
						b.result.AppImages = append(b.result.AppImages, o.Image)
					}
					if o.Err != nil {
						err = fmt.Errorf("observation: %w", o.Err)
					}
				}
				b.mu.Unlock()
				out = operationReply{Process: p, Error: errorText(err)}
				return err
			case "/fixture":
				var f wireFixture
				if err := decodeBroker(r.Body, &f); err != nil {
					return err
				}
				if f.Timeout <= 0 || time.Duration(f.Timeout) > b.budget {
					return fmt.Errorf("invalid fixture timeout")
				}
				if err := b.addSecrets(f.Redact); err != nil {
					return err
				}
				spec := FixtureSpec{Name: f.Name, Image: f.Image, BuildInputs: f.BuildInputs, SeedInputs: f.SeedInputs, Checksums: f.Checksums, SeedChecksums: f.SeedChecksums, Port: f.Port, FixedLoopbackPort: f.FixedLoopbackPort, ExportTarget: f.ExportTarget, Env: f.Env, Command: f.Command, Timeout: time.Duration(f.Timeout), Redact: b.knownSecrets()}
				if f.Seed != "" {
					spec.Seed = func(ctx context.Context, endpoint string, _ map[string][]byte) error {
						return b.callback(ctx, f.Seed, endpoint, "")
					}
				}
				if f.Ready != "" && f.ExportTarget != "" {
					spec.ReadyExport = func(ctx context.Context, endpoint, exportDir string) error {
						return b.callback(ctx, f.Ready, endpoint, exportDir)
					}
				} else if f.Ready != "" {
					spec.Ready = func(ctx context.Context, endpoint string) error { return b.callback(ctx, f.Ready, endpoint, "") }
				}
				fixture, err := b.session.StartFixture(ctx, spec)
				b.mu.Lock()
				if fixture.Fixture.Name != "" {
					b.result.Fixtures = append(b.result.Fixtures, fixture.Fixture)
				}
				b.result.Diagnostics = append(b.result.Diagnostics, fixture.Diagnostics...)
				b.mu.Unlock()
				out = operationReply{Fixture: fixture, Error: errorText(err)}
				return err
			case "/attempt":
				var event attemptEvent
				if err := decodeBroker(r.Body, &event); err != nil {
					return err
				}
				b.mu.Lock()
				defer b.mu.Unlock()
				if len(b.attempts) >= brokerRequestLimit || event.Sequence != len(b.attempts)+1 {
					return fmt.Errorf("attempt event sequence mismatch")
				}
				b.attempts = append(b.attempts, event)
			default:
				return fmt.Errorf("unknown broker operation")
			}
		}
		return nil
	}()
	if err != nil {
		if r.URL.Path != "/callback/next" {
			b.fail(err)
		}
		if _, ok := out.(operationReply); !ok {
			out = operationReply{Error: fixtureRedactor(b.knownSecrets())(err.Error())}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		if r.URL.Path != "/callback/next" {
			b.fail(err)
		}
	}
}

func (b *executionBroker) knownSecrets() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.secrets...)
}
func (b *executionBroker) addSecrets(secrets []string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.secrets)+len(secrets) > 256 {
		return fmt.Errorf("secret registration quota exceeded")
	}
	for _, s := range secrets {
		if len(s) > 65536 {
			return fmt.Errorf("secret exceeds limit")
		}
	}
	b.secrets = append(b.secrets, secrets...)
	return nil
}
func (b *executionBroker) callback(ctx context.Context, callback, endpoint, exportDir string) error {
	id, err := randomID()
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	ch := make(chan callbackReply, 1)
	b.mu.Lock()
	b.pending[id] = ch
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.pending, id); b.mu.Unlock() }()
	select {
	case b.callbacks <- callbackRequest{ExportDir: exportDir, ID: id, Callback: callback, Endpoint: endpoint, Deadline: deadline.UnixNano()}:
	case <-ctx.Done():
		return ctx.Err()
	case <-b.ctx.Done():
		return b.ctx.Err()
	}
	select {
	case reply := <-ch:
		if reply.Error != "" {
			return fmt.Errorf("callback: %s", reply.Error)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-b.ctx.Done():
		return b.ctx.Err()
	}
}
func errorText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}
