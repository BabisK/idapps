package e2e

import (
	"bytes"
	"context"
	"crypto/sha1"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type gitOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *gitOutput) Write(p []byte) (int, error) {
	n := len(p)
	if b.Len()+n > 4*1024*1024 {
		b.overflow = true
		return n, nil
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}
func git(ctx context.Context, root string, args ...string) ([]byte, error) {
	argv := append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.filemode=true", "-c", "core.ignorecase=false", "-c", "core.worktree=" + root, "-c", "core.bare=false", "-c", "core.attributesFile=/dev/null", "-c", "core.hooksPath=/dev/null", "-c", "diff.external=", "-C", root}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_GRAFT_FILE=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
	configureProcessGroup(cmd)
	cmd.WaitDelay = time.Second
	var out, stderr gitOutput
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %.1024s", args[0], err, stderr.String())
	}
	if out.overflow || stderr.overflow {
		return nil, fmt.Errorf("git output exceeded limit")
	}
	return out.Bytes(), nil
}
func parseGitPaths(data []byte) ([]string, error) {
	if len(data) == 0 {
		return []string{}, nil
	}
	if data[len(data)-1] != 0 {
		return nil, fmt.Errorf("truncated diff")
	}
	fields := bytes.Split(data[:len(data)-1], []byte{0})
	var paths []string
	for i := 0; i < len(fields); {
		status := string(fields[i])
		i++
		count := 1
		if len(status) == 0 {
			return nil, fmt.Errorf("empty status")
		}
		switch status[0] {
		case 'A', 'M', 'D', 'T':
			if len(status) != 1 {
				return nil, fmt.Errorf("invalid status")
			}
		case 'R', 'C':
			count = 2
			if len(status) < 2 {
				return nil, fmt.Errorf("invalid rename score")
			}
			score, scoreErr := strconv.Atoi(status[1:])
			if scoreErr != nil || score < 0 || score > 100 {
				return nil, fmt.Errorf("invalid rename score")
			}
			for _, c := range status[1:] {
				if c < '0' || c > '9' {
					return nil, fmt.Errorf("invalid rename score")
				}
			}
		default:
			return nil, fmt.Errorf("unsupported status")
		}
		if i+count > len(fields) {
			return nil, fmt.Errorf("truncated paths")
		}
		for j := 0; j < count; j++ {
			if len(fields[i]) == 0 {
				return nil, fmt.Errorf("empty path")
			}
			paths = append(paths, string(fields[i]))
			i++
		}
	}
	return paths, nil
}

// CompareChanges obtains complete committed evidence or a conservative reason.
func CompareChanges(ctx context.Context, root, revision string, request SelectionRequest) (SelectionRequest, []string, string, error) {
	fallback := func(reason string) (SelectionRequest, []string, string, error) {
		if ctx.Err() != nil {
			return request, nil, "", ctx.Err()
		}
		return request, nil, reason, nil
	}
	if request.Mode != "pr" && request.Mode != "push" {
		return request, nil, "", nil
	}
	if request.Base == "" || request.Head == "" || strings.Trim(request.Base, "0") == "" || strings.Trim(request.Head, "0") == "" {
		return fallback("missing or zero comparison revision")
	}
	shallow, err := git(ctx, root, "rev-parse", "--is-shallow-repository")
	if err != nil || strings.TrimSpace(string(shallow)) != "false" {
		return fallback("shallow or unavailable repository")
	}
	resolve := func(rev string) (string, error) {
		if strings.HasPrefix(rev, "-") {
			return "", fmt.Errorf("invalid revision")
		}
		b, e := git(ctx, root, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
		s := strings.TrimSpace(string(b))
		if e != nil || !hex40.MatchString(s) {
			return "", fmt.Errorf("invalid revision")
		}
		return s, nil
	}
	base, e := resolve(request.Base)
	if e != nil {
		return fallback("base revision unavailable")
	}
	head, e := resolve(request.Head)
	if e != nil {
		return fallback("head revision unavailable")
	}
	request.Base = base
	request.Head = head
	if head != revision {
		return fallback("event head differs from captured checkout")
	}
	// Inspect configuration without invoking configured content filters.
	config, e := git(ctx, root, "config", "--includes", "--null", "--list")
	if e != nil {
		return fallback("repository filter configuration unavailable")
	}
	for _, entry := range bytes.Split(config, []byte{0}) {
		key, _, _ := strings.Cut(string(entry), "\n")
		key = strings.ToLower(key)
		if strings.HasPrefix(key, "filter.") && (strings.HasSuffix(key, ".clean") || strings.HasSuffix(key, ".process")) {
			return fallback("repository configures external content filters")
		}
	}
	// The index can hide tracked content from status via skip-worktree or assume-unchanged.
	flags, e := git(ctx, root, "ls-files", "-v", "-z")
	if e != nil || (len(flags) > 0 && flags[len(flags)-1] != 0) {
		return fallback("index flags unavailable")
	}
	for _, entry := range bytes.Split(flags, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		if len(entry) < 3 || entry[0] != 'H' || entry[1] != ' ' {
			return fallback("index contains hidden or unsupported file flags")
		}
	}
	// Compare raw tracked bytes and executable mode to the index, independently of
	// Git's CRLF, ident and working-tree encoding normalization.
	entries, e := git(ctx, root, "ls-files", "--stage", "-z")
	if e != nil || (len(entries) > 0 && entries[len(entries)-1] != 0) {
		return fallback("index contents unavailable")
	}
	for _, entry := range bytes.Split(entries, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		metadata, name, ok := strings.Cut(string(entry), "\t")
		fields := strings.Fields(metadata)
		if !ok || len(fields) != 3 || fields[2] != "0" || (fields[0] != "100644" && fields[0] != "100755") || !hex40.MatchString(fields[1]) {
			return fallback("unsupported index entry")
		}
		filename := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Lstat(filename)
		if err != nil || !info.Mode().IsRegular() || ((info.Mode().Perm()&0111) != 0) != (fields[0] == "100755") {
			return fallback("tracked file mode or type differs from index")
		}
		h := sha1.New()
		fmt.Fprintf(h, "blob %d\x00", info.Size())
		n, err := streamFileContext(ctx, filename, h)
		if err != nil || n != info.Size() {
			return fallback("tracked file cannot be read")
		}
		after, err := os.Lstat(filename)
		if err != nil || !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
			return fallback("tracked file changed during inspection")
		}

		if fmt.Sprintf("%x", h.Sum(nil)) != fields[1] {
			return fallback("tracked file bytes differ from index")
		}
	}
	status, e := git(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching")
	if e != nil || len(status) != 0 {
		return fallback("checkout has local changes or status is unavailable")
	}
	// Git does not report empty directories, but capture includes them.
	empty := false
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == filepath.Join(root, ".git") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == ".git" {
			return fmt.Errorf("nested Git metadata")
		}
		if !d.IsDir() {
			return nil
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			empty = true
		}
		return nil
	})
	if walkErr != nil || empty {
		return fallback("checkout contains untracked empty directories or cannot be inspected")
	}
	if request.Mode == "pr" {
		b, e := git(ctx, root, "merge-base", "--all", base, head)
		if e != nil {
			return fallback("merge-base unavailable")
		}
		fields := strings.Fields(string(b))
		if len(fields) != 1 || !hex40.MatchString(fields[0]) {
			return fallback("merge-base is ambiguous")
		}
		base = fields[0]
		request.Base = base
	}
	b, e := git(ctx, root, "diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z", "-M", base, head, "--")
	if e != nil {
		return fallback("comparison unavailable")
	}
	paths, e := parseGitPaths(b)
	if e != nil {
		return fallback("malformed comparison output")
	}
	return request, paths, "", nil
}
