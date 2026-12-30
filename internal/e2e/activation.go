package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/eumorphon/idapps/internal/storage"
	"github.com/eumorphon/idapps/internal/update"
)

// Activate validates and installs the complete captured catalogue into isolated paths.
func (c *Checkout) Activate(ctx context.Context, paths storage.Paths, version string) (*GenerationProvenance, error) {
	hashBefore, err := inventory(c.Root, "")
	if err != nil || hashBefore != c.Candidate.ContentSHA256 {
		return nil, fmt.Errorf("captured checkout changed before activation")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	root := filepath.Join(c.Root, "catalogue")
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			rel, e := filepath.Rel(root, p)
			if e != nil {
				return e
			}
			_, e = zw.Create("repo/catalogue/" + filepath.ToSlash(rel) + "/")
			return e
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsafe catalogue entry %s", p)
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		w, e := zw.Create("repo/catalogue/" + filepath.ToSlash(rel))
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	})
	if err != nil {
		return nil, fmt.Errorf("archive catalogue: %w", err)
	}
	hashAfter, err := inventory(c.Root, "")
	if err != nil || hashAfter != c.Candidate.ContentSHA256 {
		return nil, fmt.Errorf("captured checkout changed during archive")
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(buf.Bytes())
	hash := hex.EncodeToString(sum[:])
	g := &update.Generation{Commit: c.Candidate.Revision, SHA256: hash, Bytes: buf.Bytes()}
	store, err := update.NewStore(paths, version)
	if err != nil {
		return nil, err
	}
	err = store.WithLock(ctx, func() error {
		if e := store.Activate(g, c.Binary); e != nil {
			return e
		}
		_, revision, e := store.Snapshot()
		if e != nil {
			return e
		}
		if revision != g.Commit {
			return fmt.Errorf("active revision mismatch")
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("activate candidate: %w", err)
	}
	return &GenerationProvenance{Commit: g.Commit, ArchiveSHA256: hash}, nil
}
