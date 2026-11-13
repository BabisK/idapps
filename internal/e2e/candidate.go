package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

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
	moduleCache, err = filepath.Abs(moduleCache)
	if err != nil {
		return nil, err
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
	rev := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--verify", "HEAD")
	rev.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	out, err := rev.Output()
	if err != nil {
		return c, fmt.Errorf("checkout revision: %w", err)
	}
	c.Candidate.Revision = strings.TrimSpace(string(out))
	if !hex40.MatchString(c.Candidate.Revision) {
		return c, fmt.Errorf("invalid checkout revision")
	}
	hash, err := inventory(root, c.Root)
	if err != nil {
		return c, fmt.Errorf("capture checkout: %w", err)
	}
	c.Candidate.ContentSHA256 = hash
	modBytes, err := os.ReadFile(filepath.Join(c.Root, "go.mod"))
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
	if err = checkReplacements(c.Root); err != nil {
		return c, err
	}
	goExe := filepath.Join(runtime.GOROOT(), "bin", "go")
	cmd := exec.CommandContext(ctx, goExe, "build", "-mod=readonly", "-buildvcs=false", "-o", c.Binary, ".")
	cmd.Dir = c.Root
	cmd.Env = []string{"PATH=" + filepath.Join(runtime.GOROOT(), "bin"), "HOME=" + tmp, "GOENV=off", "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0", "GOCACHE=" + filepath.Join(tmp, "gocache"), "GOMODCACHE=" + moduleCache, "TMPDIR=" + tmp}
	buildErr := build(cmd)
	rev = exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--verify", "HEAD")
	rev.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	latest, revErr := rev.Output()
	original, e1 := inventory(root, "")
	captured, e2 := inventory(c.Root, "")
	if revErr != nil || strings.TrimSpace(string(latest)) != c.Candidate.Revision || e1 != nil || e2 != nil || original != hash || captured != hash {
		return c, fmt.Errorf("checkout changed during capture or build")
	}
	if buildErr != nil {
		return c, fmt.Errorf("build candidate: %w", buildErr)
	}
	b, err := os.ReadFile(c.Binary)
	if err != nil {
		return c, err
	}
	sum := sha256.Sum256(b)
	c.Build = &BuildProvenance{BinarySHA256: hex.EncodeToString(sum[:])}
	return c, nil
}

func inventory(root, dest string) (string, error) {
	h := sha256.New()
	frame := func(b []byte) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(b)))
		h.Write(n[:])
		h.Write(b)
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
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
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		after, err := os.Lstat(p)
		if err != nil || !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
			return fmt.Errorf("entry changed: %q", rel)
		}
		frame(b)
		if dest != "" {
			return os.WriteFile(target, b, 0600|(info.Mode().Perm()&0111))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func checkReplacements(root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "go.mod" {
			return nil
		}
		b, e := os.ReadFile(p)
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
