package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/eumorphon/idapps/internal/engine"
	"github.com/eumorphon/idapps/internal/storage"
)

// Isolation selects the physical engine before creating private launcher state.
type Isolation struct {
	Root      string
	Endpoint  engine.Endpoint
	Paths     storage.Paths
	ownedRoot string
}

func NewIsolation() (*Isolation, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("e2e runtime requires Linux")
	}
	endpoint, err := engine.SelectEndpoint()
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "idapps-e2e-state-")
	if err != nil {
		return nil, err
	}
	i := &Isolation{Root: root, ownedRoot: root, Endpoint: endpoint, Paths: storage.Paths{Cache: filepath.Join(root, "cache", "idapps", "catalogues"), Config: filepath.Join(root, "config", "idapps"), Bin: filepath.Join(root, "data", "idapps", "bin")}}
	for _, d := range []string{"home", "cache", "config", "data", "docker"} {
		if err = os.Mkdir(filepath.Join(root, d), 0700); err != nil {
			os.RemoveAll(root)
			return nil, err
		}
	}
	return i, nil
}
func (i *Isolation) Close() error {
	if i.ownedRoot == "" {
		return fmt.Errorf("isolation is not owned")
	}
	return os.RemoveAll(i.ownedRoot)
}

// InvocationOptions supplies all process inputs. Redact must list each known
// credential appearing in argv, environment, stdin, output or diagnostics.
type InvocationOptions struct {
	Args    []string
	Stdin   []byte
	Dir     string
	Env     map[string]string
	Redact  []string
	Timeout time.Duration
	State   *Isolation
}

// Invoke runs the built launcher and returns partial process and observation evidence on error.
func (c *Checkout) Invoke(ctx context.Context, opt InvocationOptions) (Process, []Observation, error) {
	return c.invoke(ctx, opt, nil)
}

// InvokeSession runs the launcher through the session's private acquisition proxy.
func (c *Checkout) InvokeSession(ctx context.Context, session *Session, opt InvocationOptions) (p Process, observations []Observation, retErr error) {
	defer func() { retErr = redactInvocationError(retErr, opt.Redact) }()
	if session == nil || opt.State != session.State {
		return Process{}, nil, fmt.Errorf("invocation requires the session's isolation")
	}
	if opt.Timeout <= 0 {
		return Process{}, nil, fmt.Errorf("a positive invocation timeout is required")
	}
	ctx, cancel := context.WithTimeout(ctx, opt.Timeout)
	defer cancel()
	done, err := session.beginAcquisition()
	if err != nil {
		return Process{}, nil, err
	}
	defer done()
	if err = session.sameEngine(ctx); err != nil {
		return Process{}, nil, err
	}
	if err = session.preflightInvocation(ctx, c.Binary, opt.Args); err != nil {
		return Process{}, nil, err
	}
	return c.invoke(ctx, opt, session)
}

func (c *Checkout) invoke(ctx context.Context, opt InvocationOptions, session *Session) (p Process, observations []Observation, retErr error) {
	p = Process{Argv: append([]string{"idapps"}, opt.Args...)}
	secrets := make(map[string]bool)
	for _, v := range opt.Redact {
		if v != "" {
			secrets[v] = true
		}
	}
	ordered := make([]string, 0, len(secrets))
	for v := range secrets {
		ordered = append(ordered, v)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) != len(ordered[j]) {
			return len(ordered[i]) > len(ordered[j])
		}
		return ordered[i] < ordered[j]
	})
	replacements := make([]string, 0, len(ordered)*2)
	for _, v := range ordered {
		replacements = append(replacements, v, "[REDACTED]")
	}
	replacer := strings.NewReplacer(replacements...)
	clean := func(s string) string { return strings.ToValidUTF8(replacer.Replace(s), "�") }
	defer func() {
		retErr = redactInvocationError(retErr, opt.Redact)
	}()
	for i := range p.Argv {
		p.Argv[i] = clean(p.Argv[i])
	}
	if c.Build != nil {
		b, err := os.ReadFile(c.Binary)
		if err != nil {
			return p, nil, err
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != c.Build.BinarySHA256 {
			return p, nil, fmt.Errorf("candidate binary changed")
		}
	}
	if opt.Timeout <= 0 {
		return p, nil, fmt.Errorf("a positive invocation timeout is required")
	}
	if !filepath.IsAbs(opt.Dir) {
		return p, nil, fmt.Errorf("working directory must be absolute")
	}
	if opt.State == nil {
		return p, nil, fmt.Errorf("isolated state is required")
	}
	if opt.State.ownedRoot == "" || opt.State.Root != opt.State.ownedRoot {
		return p, nil, fmt.Errorf("isolation is not owned")
	}
	if err := isolatedDir(opt.State.Root, opt.Dir); err != nil {
		return p, nil, err
	}
	for _, name := range []string{"home", "cache", "config", "data", "docker"} {
		if err := isolatedDir(opt.State.Root, filepath.Join(opt.State.Root, name)); err != nil {
			return p, nil, fmt.Errorf("invalid isolated %s directory: %w", name, err)
		}
	}
	root, err := os.MkdirTemp(c.temporary, "invoke-")
	if err != nil {
		return p, nil, err
	}
	defer os.RemoveAll(root)
	endpoint := opt.State.Endpoint
	if session != nil {
		endpoint = session.endpoint
	}
	o, host, err := startObserverWithSession(root, endpoint, session)
	if err != nil {
		return p, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, opt.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Binary, opt.Args...)
	configureProcessGroup(cmd)
	cmd.Dir = opt.Dir
	cmd.WaitDelay = time.Second
	cmd.Stdin = bytes.NewReader(opt.Stdin)
	cmd.Env = []string{"HOME=" + filepath.Join(opt.State.Root, "home"), "XDG_CACHE_HOME=" + filepath.Join(opt.State.Root, "cache"), "XDG_CONFIG_HOME=" + filepath.Join(opt.State.Root, "config"), "XDG_DATA_HOME=" + filepath.Join(opt.State.Root, "data"), "DOCKER_CONFIG=" + filepath.Join(opt.State.Root, "docker"), "DOCKER_HOST=" + host, "DOCKER_CONTEXT="}
	for k, v := range opt.Env {
		if k == "HOME" || strings.HasPrefix(k, "XDG_") || strings.HasPrefix(k, "DOCKER_") || strings.HasPrefix(k, "LD_") || strings.HasPrefix(k, "DYLD_") || strings.ContainsAny(k, "=\x00") || strings.ContainsRune(v, 0) {
			o.close()
			return p, nil, fmt.Errorf("unsafe environment override")
		}
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	lookahead := 0
	for _, secret := range ordered {
		if len(secret) > lookahead {
			lookahead = len(secret)
		}
	}
	stdout, stderr := cappedOutput{lookahead: lookahead}, cappedOutput{lookahead: lookahead}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	observations = o.close()
	defer func() { retErr = errors.Join(retErr, o.acquisitionError()) }()
	for i := range observations {
		if observations[i].Err != nil {
			observations[i].Err = fmt.Errorf("%s", clean(observations[i].Err.Error()))
		}
	}
	p.Stdout = stdout.redacted(ordered)
	p.Stderr = stderr.redacted(ordered)
	if cmd.ProcessState != nil {
		n := cmd.ProcessState.ExitCode()
		if n >= 0 {
			p.ExitCode = &n
		}
	}
	if ctx.Err() != nil {
		return p, observations, ctx.Err()
	}
	if stdout.truncated || stderr.truncated {
		return p, observations, fmt.Errorf("launcher output truncated")
	}
	if _, ok := err.(*exec.ExitError); ok {
		return p, observations, nil
	}
	return p, observations, err
}

// isolatedDir refuses foreign paths and symlinks, including symlinks within the state tree.
func isolatedDir(root, dir string) error {
	if !filepath.IsAbs(root) || !filepath.IsAbs(dir) {
		return fmt.Errorf("isolated paths must be absolute")
	}
	root = filepath.Clean(root)
	dir = filepath.Clean(dir)
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("working directory outside isolated state")
	}
	current := root
	parts := []string{}
	if rel != "." {
		parts = strings.Split(rel, string(filepath.Separator))
	}
	for _, part := range append([]string{""}, parts...) {
		if part != "" {
			current = filepath.Join(current, part)
		}
		info, err := os.Lstat(current)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("working directory is not an isolated directory")
		}
	}
	return nil
}

const streamLimit = 1 << 20

type cappedOutput struct {
	buf       bytes.Buffer
	truncated bool
	dropped   bool
	lookahead int
}

func (c *cappedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if c.buf.Len()+len(p) > streamLimit {
		c.truncated = true
	}
	remaining := streamLimit + c.lookahead - c.buf.Len()
	if remaining > 0 {
		take := len(p)
		if take > remaining {
			take = remaining
		}
		c.buf.Write(p[:take])
	}
	if n > remaining {
		c.truncated = true
		c.dropped = true
	}
	return n, nil
}
func (c *cappedOutput) redacted(secrets []string) string {
	pairs := make([]string, 0, len(secrets)*2)
	for _, secret := range secrets {
		if secret != "" {
			pairs = append(pairs, secret, "[REDACTED]")
		}
	}
	raw := strings.NewReplacer(pairs...).Replace(c.buf.String())
	if c.dropped {
		longest := 0
		for _, secret := range secrets {
			max := len(secret) - 1
			if max > len(raw) {
				max = len(raw)
			}
			for n := max; n > longest; n-- {
				if strings.HasSuffix(raw, secret[:n]) {
					longest = n
					break
				}
			}
		}
		raw = raw[:len(raw)-longest]
	}
	s := strings.ToValidUTF8(raw, "�")
	if len(s) > streamLimit {
		s = strings.ToValidUTF8(s[:streamLimit], "�")
	}
	if c.truncated {
		s += "\n[output truncated]"
	}
	return s
}

type invocationError struct {
	message string
	cause   error
}

func (e *invocationError) Error() string { return e.message }
func (e *invocationError) Unwrap() error { return e.cause }
func redactInvocationError(err error, secrets []string) error {
	if err == nil {
		return nil
	}
	clean := fixtureRedactor(secrets)
	text := clean(err.Error())
	if text == err.Error() {
		return err
	}
	return &invocationError{message: text, cause: err}
}
