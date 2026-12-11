package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"
)

// Local stores files in a directory. os.Root confines every access to it (no ../ or symlink escape).
type Local struct{ root *os.Root }

func (l *Local) Close() error { return l.root.Close() }

func NewLocal(root, dataDir string) (*Local, error) {
	if !filepath.IsAbs(root) {
		root = filepath.Join(dataDir, root)
	}
	if err := os.MkdirAll(filepath.Join(root, Internal, "tmp"), 0o750); err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	return &Local{r}, nil
}

func name(p string) string {
	if p == "" {
		return "."
	}
	return p
}

func toInfo(fi fs.FileInfo) Info {
	return Info{Name: fi.Name(), IsDir: fi.IsDir(), Size: fi.Size(), MTime: fi.ModTime()}
}

func (l *Local) Stat(_ context.Context, p string) (Info, error) {
	fi, err := l.root.Stat(name(p))
	if err != nil {
		return Info{}, err
	}
	i := toInfo(fi)
	i.Name = path.Base(p)
	return i, nil
}

func (l *Local) List(_ context.Context, dir string) ([]Info, error) {
	f, err := l.root.Open(name(dir))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ents, err := f.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(ents))
	for _, e := range ents {
		if dir == "" && e.Name() == Internal {
			continue
		}
		if e.Type()&fs.ModeSymlink != 0 {
			continue // os.Root refuses to follow escaping links anyway; don't show them
		}
		fi, err := e.Info()
		if err != nil {
			continue // vanished between readdir and stat
		}
		out = append(out, toInfo(fi))
	}
	return out, nil
}

func (l *Local) Open(_ context.Context, p string) (io.ReadSeekCloser, error) {
	return l.root.Open(name(p))
}

func (l *Local) tmpName() string {
	b := make([]byte, 12)
	rand.Read(b)
	return Internal + "/tmp/" + hex.EncodeToString(b)
}

func (l *Local) Write(ctx context.Context, p string, r io.Reader, size int64, mtime time.Time) (Info, error) {
	tmp := l.tmpName()
	f, err := l.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return Info{}, err
	}
	n, err := io.Copy(f, r)
	if err == nil && size >= 0 && n != size {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && !mtime.IsZero() {
		err = l.root.Chtimes(tmp, mtime, mtime)
	}
	if err == nil {
		err = l.root.Rename(tmp, p)
	}
	if err != nil {
		l.root.Remove(tmp)
		return Info{}, err
	}
	return l.Stat(ctx, p)
}

func (l *Local) Mkdir(_ context.Context, p string) error { return l.root.Mkdir(p, 0o750) }

func (l *Local) Remove(_ context.Context, p string) error { return l.root.RemoveAll(p) }

func (l *Local) Rename(_ context.Context, from, to string) error { return l.root.Rename(from, to) }

func (l *Local) Copy(ctx context.Context, from, to string) error {
	fi, err := l.root.Stat(from)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		src, err := l.root.Open(from)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = l.Write(ctx, to, src, fi.Size(), fi.ModTime())
		return err
	}
	if err := l.root.Mkdir(to, 0o750); err != nil {
		return err
	}
	ents, err := l.List(ctx, from)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if err := l.Copy(ctx, path.Join(from, e.Name), path.Join(to, e.Name)); err != nil {
			return err
		}
	}
	return nil
}
