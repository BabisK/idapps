package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

// Checkout holds private captured inputs and the executable built from them.
// Close removes local artifacts; it never touches Docker resources.
type Checkout struct {
	Candidate                       Candidate
	Build                           *BuildProvenance
	Root, Binary, temporary, source string
}

func (c *Checkout) Close() error { return os.RemoveAll(c.temporary) }

// Capture builds the exact checkout using an existing offline module cache.
func Capture(ctx context.Context, root, moduleCache string) (*Checkout, error) {
	return captureWithBuild(ctx, root, moduleCache, func(cmd *exec.Cmd) error { return cmd.Run() })
}

func captureWithBuild(ctx context.Context, root, moduleCache string, build func(*exec.Cmd) error) (*Checkout, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	moduleCache, err = filepath.Abs(moduleCache)
	if err != nil {
		return nil, err
	}
	moduleCache, err = filepath.EvalSymlinks(moduleCache)
	if err != nil {
		return nil, fmt.Errorf("module cache: %w", err)
	}
	info, err := os.Stat(moduleCache)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("module cache must be an existing directory")
	}
	c := &Checkout{source: root}
	tmp, err := os.MkdirTemp("", "idapps-e2e-")
	if err != nil {
		return c, err
	}
	c.temporary = tmp
	rel, relErr := filepath.Rel(root, tmp)
	if relErr != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		os.RemoveAll(tmp)
		return c, fmt.Errorf("temporary directory must be outside checkout")
	}
	rel, relErr = filepath.Rel(root, moduleCache)
	if relErr != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return c, fmt.Errorf("module cache must be outside checkout")
	}
	c.Root = filepath.Join(tmp, "source")
	c.Binary = filepath.Join(tmp, "idapps")
	out, err := git(ctx, root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return c, fmt.Errorf("checkout revision: %w", err)
	}
	c.Candidate.Revision = strings.TrimSpace(string(out))
	if !hex40.MatchString(c.Candidate.Revision) {
		return c, fmt.Errorf("invalid checkout revision")
	}
	hash, err := inventoryContext(ctx, root, c.Root)
	if err != nil {
		return c, fmt.Errorf("capture checkout: %w", err)
	}
	c.Candidate.ContentSHA256 = hash
	modBytes, err := readFileContext(ctx, filepath.Join(c.Root, "go.mod"))
	if err != nil {
		return c, err
	}
	mod, err := modfile.Parse("go.mod", modBytes, nil)
	if err != nil {
		return c, err
	}
	if mod.Go == nil {
		return c, fmt.Errorf("repository does not pin a Go version")
	}
	if runtime.Version() != "go"+mod.Go.Version {
		return c, fmt.Errorf("repository requires Go %s; available toolchain is %s", mod.Go.Version, runtime.Version())
	}
	if err = checkReplacementsContext(ctx, c.Root); err != nil {
		return c, err
	}
	goExe := filepath.Join(runtime.GOROOT(), "bin", "go")
	cmd := exec.CommandContext(ctx, goExe, "build", "-mod=readonly", "-buildvcs=false", "-o", c.Binary, ".")
	cmd.Dir = c.Root
	cmd.Env = []string{"PATH=" + filepath.Join(runtime.GOROOT(), "bin"), "HOME=" + tmp, "GOENV=off", "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0", "GOCACHE=" + filepath.Join(tmp, "gocache"), "GOMODCACHE=" + moduleCache, "TMPDIR=" + tmp}
	configureProcessGroup(cmd)
	cmd.WaitDelay = time.Second
	var buildOutput limitedOutput
	cmd.Stdout, cmd.Stderr = &buildOutput, &buildOutput
	buildErr := build(cmd)
	latest, revErr := git(ctx, root, "rev-parse", "--verify", "HEAD^{commit}")
	if revErr != nil {
		return c, fmt.Errorf("inspect checkout revision: %w", revErr)
	}
	original, e1 := inventoryContext(ctx, root, "")
	if e1 != nil {
		return c, fmt.Errorf("inspect source after build: %w", e1)
	}
	captured, e2 := inventoryContext(ctx, c.Root, "")
	if e2 != nil {
		return c, fmt.Errorf("inspect capture after build: %w", e2)
	}
	if strings.TrimSpace(string(latest)) != c.Candidate.Revision || original != hash || captured != hash {
		return c, fmt.Errorf("checkout changed during capture or build")
	}
	if buildErr != nil {
		return c, fmt.Errorf("build candidate: %w", buildErr)
	}
	h := sha256.New()
	if _, err := streamFileContext(ctx, c.Binary, h); err != nil {
		return c, err
	}
	c.Build = &BuildProvenance{BinarySHA256: hex.EncodeToString(h.Sum(nil))}
	return c, nil
}

func inventory(root, dest string) (string, error) {
	return inventoryContext(context.Background(), root, dest)
}

func inventoryContext(ctx context.Context, root, dest string) (string, error) {
	h := sha256.New()
	frame := func(b []byte) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(b)))
		h.Write(n[:])
		h.Write(b)
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel == "." {
			if dest != "" {
				return os.MkdirAll(dest, 0700)
			}
			return nil
		}
		if rel == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("unsafe entry %q", rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("unsafe entry %q", rel)
		}
		frame([]byte(filepath.ToSlash(rel)))
		typ := byte('f')
		if info.IsDir() {
			typ = 'd'
		}
		frame([]byte{typ})
		frame([]byte{byte(info.Mode().Perm() & 0111)})
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			if dest != "" {
				return os.Mkdir(target, 0600|(info.Mode().Perm()&0111))
			}
			return nil
		}
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(info.Size()))
		_, _ = h.Write(size[:])
		var writer io.Writer = h
		var output *os.File
		if dest != "" {
			output, err = os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600|(info.Mode().Perm()&0111))
			if err != nil {
				return err
			}
			writer = io.MultiWriter(h, output)
		}
		count, readErr := streamFileContext(ctx, p, writer)
		if output != nil {
			closeErr := output.Close()
			if readErr == nil {
				readErr = closeErr
			}
		}
		if readErr != nil {
			return readErr
		}
		after, err := os.Lstat(p)
		if err != nil {
			return fmt.Errorf("inspect entry %q: %w", rel, err)
		}
		if !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) || count != info.Size() {
			return fmt.Errorf("entry changed: %q", rel)
		}

		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func checkReplacements(root string) error {
	return checkReplacementsContext(context.Background(), root)
}
func checkReplacementsContext(ctx context.Context, root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "go.mod" {
			return nil
		}
		b, e := readFileContext(ctx, p)
		if e != nil {
			return e
		}
		m, e := modfile.Parse(p, b, nil)
		if e != nil {
			return e
		}
		for _, r := range m.Replace {
			if r.New.Version != "" {
				continue
			}
			target := r.New.Path
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(p), target)
			}
			rel, e := filepath.Rel(root, filepath.Clean(target))
			if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("external local replacement in %s", p)
			}
		}
		return nil
	})
}

// Cancellation is checked between reads; a blocked filesystem call cannot be interrupted here.
func readFileContext(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var b bytes.Buffer
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = b.Write(buf[:n])
		}
		if err == io.EOF {
			return b.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func streamFileContext(ctx context.Context, path string, dest io.Writer) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var total int64
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, e := f.Read(buf)
		if n > 0 {
			written, werr := dest.Write(buf[:n])
			total += int64(written)
			if werr != nil {
				return total, werr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if e == io.EOF {
			return total, nil
		}
		if e != nil {
			return total, e
		}
	}
}
