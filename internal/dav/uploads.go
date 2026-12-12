package dav

import (
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ncclone/internal/users"
)

// Chunked upload v2: MKCOL uploads/{user}/{id}; PUT …/{id}/{n}; MOVE …/{id}/.file → final path; DELETE aborts.
// Chunks are staged on local disk under UploadDir/{userID}/{id}.
// shortcut: staging is node-local; multi-node deployments need UploadDir on shared storage.

func (h *Handler) uploads(w http.ResponseWriter, r *http.Request, u *users.User) {
	name, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, uploadsPrefix), "/")
	if !strings.EqualFold(name, u.Username) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	rest, ok := cleanPath(rest)
	segs := strings.Split(rest, "/")
	if !ok || rest == "" || len(segs) > 2 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	dir := filepath.Join(h.UploadDir, strconv.FormatInt(u.ID, 10), segs[0])
	prefix := uploadsPrefix + u.Username + "/" + segs[0]

	if len(segs) == 1 {
		switch r.Method {
		case "MKCOL":
			if _, err := os.Stat(dir); err == nil {
				http.Error(w, "exists", http.StatusMethodNotAllowed)
				return
			}
			if err := os.MkdirAll(dir, 0o750); err != nil {
				fail(w, r, err)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			os.RemoveAll(dir)
			w.WriteHeader(http.StatusNoContent)
		case "PROPFIND":
			h.listChunks(w, r, dir, prefix)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	chunk := segs[1]
	if _, err := os.Stat(dir); err != nil {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	switch {
	case r.Method == http.MethodPut && !strings.HasPrefix(chunk, "."):
		// Caps stop an authenticated user filling the disk with staged chunks (assembly later spools them again).
		staged := dirSize(filepath.Dir(dir))
		room := h.maxStaged() - staged
		if q, err := h.FS.QuotaRoom(r.Context(), u); err != nil {
			fail(w, r, err)
			return
		} else if q >= 0 && q-staged < room {
			room = q - staged // staged chunks count against the user's quota too
		}
		if room <= 0 || (r.ContentLength > h.maxChunk()) {
			http.Error(w, "upload staging limit reached", http.StatusInsufficientStorage)
			return
		}
		ceiling := staged + room // total staged bytes this user may hold; parallel chunk PUTs recheck it below
		tmp, err := os.CreateTemp(dir, ".part-*")
		if err != nil {
			fail(w, r, err)
			return
		}
		n, err := io.Copy(tmp, io.LimitReader(r.Body, min(h.maxChunk(), room)+1))
		if err == nil && n > min(h.maxChunk(), room) {
			err = errStagingLimit
		}
		if err == nil && r.ContentLength >= 0 && n != r.ContentLength {
			err = io.ErrUnexpectedEOF
		}
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			final := filepath.Join(dir, chunk)
			if err = os.Rename(tmp.Name(), final); err == nil && dirSize(filepath.Dir(dir)) > ceiling {
				os.Remove(final) // another chunk landed meanwhile and together they overflow: drop this one, the client retries
				err = errStagingLimit
			}
		}
		if err != nil {
			os.Remove(tmp.Name())
			if err == errStagingLimit {
				http.Error(w, "upload staging limit reached", http.StatusInsufficientStorage)
				return
			}
			fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	case r.Method == "MOVE" && chunk == ".file":
		h.assemble(w, r, u, dir)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// chunks returns the chunk files in assembly order: numeric when all names are numbers, else by name.
func chunks(dir string) ([]fs.DirEntry, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []fs.DirEntry
	numeric := true
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := strconv.ParseUint(e.Name(), 10, 64); err != nil {
			numeric = false
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if numeric {
			a, _ := strconv.ParseUint(out[i].Name(), 10, 64)
			b, _ := strconv.ParseUint(out[j].Name(), 10, 64)
			return a < b
		}
		return out[i].Name() < out[j].Name()
	})
	return out, nil
}

// contiguous reports whether the sorted chunks are numbers that follow each other without a gap.
func contiguous(list []fs.DirEntry) bool {
	for i, c := range list {
		n, err := strconv.ParseUint(c.Name(), 10, 64)
		if err != nil {
			return false
		}
		if p, _ := strconv.ParseUint(list[0].Name(), 10, 64); n != p+uint64(i) {
			return false
		}
	}
	return len(list) > 0
}

type chunkReader struct {
	dir    string
	chunks []fs.DirEntry
	file   *os.File
}

func (r *chunkReader) Read(p []byte) (int, error) {
	for {
		if r.file == nil {
			if len(r.chunks) == 0 {
				return 0, io.EOF
			}
			f, err := os.Open(filepath.Join(r.dir, r.chunks[0].Name()))
			if err != nil {
				return 0, err
			}
			r.file = f
			r.chunks = r.chunks[1:]
		}
		n, err := r.file.Read(p)
		if err != io.EOF {
			return n, err
		}
		if err := r.Close(); err != nil {
			return n, err
		}
		if n > 0 {
			return n, nil
		}
	}
}

func (r *chunkReader) Close() error {
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

func (h *Handler) assemble(w http.ResponseWriter, r *http.Request, u *users.User, dir string) {
	dst, ok := h.destination(r, u)
	if !ok {
		http.Error(w, "bad destination", http.StatusBadRequest)
		return
	}
	if !h.writable(w, r, u, dst) {
		return
	}
	list, err := chunks(dir)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !contiguous(list) {
		http.Error(w, "chunks are missing or not numbered consecutively", http.StatusBadRequest)
		return
	}
	var total int64
	for _, c := range list {
		fi, err := c.Info()
		if err != nil {
			fail(w, r, err)
			return
		}
		total += fi.Size()
	}
	if want := r.Header.Get("OC-Total-Length"); want != "" && want != strconv.FormatInt(total, 10) {
		http.Error(w, "assembled size does not match OC-Total-Length", http.StatusBadRequest)
		return
	}
	body := &chunkReader{dir: dir, chunks: list}
	defer body.Close()
	if h.store(w, r, u, dst, body, total) {
		body.Close() // Windows can't delete open files
		os.RemoveAll(dir)
	}
}

func xmlName(ns, local string) xml.Name { return xml.Name{Space: ns, Local: local} }

func (h *Handler) listChunks(w http.ResponseWriter, r *http.Request, dir, prefix string) {
	fi, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	d, ok := depth(w, r)
	if !ok {
		return
	}
	want, err := parsePropfind(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad PROPFIND body", http.StatusBadRequest)
		return
	}
	stat := func(fi fs.FileInfo, dir bool) []prop {
		ps := []prop{
			{xmlName(nsDAV, "getlastmodified"), fi.ModTime().UTC().Format(http.TimeFormat)},
			{xmlName(nsDAV, "getetag"), escape(quote(strconv.FormatInt(fi.ModTime().UnixNano(), 36)))},
		}
		if dir {
			return append(ps, prop{xmlName(nsDAV, "resourcetype"), "<d:collection/>"})
		}
		return append(ps, prop{xmlName(nsDAV, "resourcetype"), ""},
			prop{xmlName(nsDAV, "getcontentlength"), strconv.FormatInt(fi.Size(), 10)})
	}
	m := newMultistatus()
	m.add(h.BasePath+prefix+"/", stat(fi, true), want)
	if d == 1 {
		list, err := chunks(dir)
		if err != nil {
			fail(w, r, err)
			return
		}
		for _, c := range list {
			if cfi, err := c.Info(); err == nil {
				m.add(h.BasePath+prefix+"/"+c.Name(), stat(cfi, false), want)
			}
		}
	}
	m.send(w)
}

// SweepUploads removes staged uploads untouched for longer than maxAge.
func SweepUploads(uploadDir string, maxAge time.Duration) {
	users, _ := os.ReadDir(uploadDir)
	for _, u := range users {
		if !u.IsDir() { // a spool file (put-*) left behind by a crash
			if fi, err := u.Info(); err == nil && strings.HasPrefix(u.Name(), "put-") && time.Since(fi.ModTime()) > maxAge {
				os.Remove(filepath.Join(uploadDir, u.Name()))
			}
			continue
		}
		ups, _ := os.ReadDir(filepath.Join(uploadDir, u.Name()))
		for _, up := range ups {
			if fi, err := up.Info(); err == nil && time.Since(fi.ModTime()) > maxAge {
				os.RemoveAll(filepath.Join(uploadDir, u.Name(), up.Name()))
			}
		}
	}
}

// Defaults for the config options uploads.max_chunk_mb and uploads.max_staged_mb. All chunks of an upload stay
// staged until the closing MOVE, so max_staged_mb is also the largest file that can be uploaded in chunks.
const (
	defaultMaxChunk  = 1 << 30  // Nextcloud allows 5 GiB; clients default to ~10-100 MiB
	defaultMaxStaged = 20 << 30 // all unfinished uploads of one user together
)

func (h *Handler) maxChunk() int64 {
	if h.MaxChunk > 0 {
		return h.MaxChunk
	}
	return defaultMaxChunk
}

func (h *Handler) maxStaged() int64 {
	if h.MaxStaged > 0 {
		return h.MaxStaged
	}
	return defaultMaxStaged
}

var errStagingLimit = errors.New("upload staging limit reached")

func dirSize(root string) (n int64) {
	filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
