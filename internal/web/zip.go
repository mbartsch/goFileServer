package web

import (
	"archive/zip"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"ncclone/internal/dav"
	"ncclone/internal/users"
)

func (h *Handler) registerSearch(mux *http.ServeMux) { mux.HandleFunc("GET /search", h.searchPage) }

// zipPage streams a zip of the named items of one folder (GET /zip?path=dir&n=a&n=b). Everything goes through vfs,
// so the user only gets what they may read. shortcut: unreadable files are skipped silently, add an error list if that confuses users.
func (h *Handler) zipPage(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	dir := strings.Trim(path.Clean("/"+r.URL.Query().Get("path")), "/")
	names := r.URL.Query()["n"]
	if len(names) == 0 {
		http.Error(w, "nothing selected", http.StatusBadRequest)
		return
	}
	for _, n := range names {
		if n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\`) {
			http.Error(w, "bad name", http.StatusBadRequest)
			return
		}
		if _, err := h.FS.Stat(r.Context(), id.User, path.Join(dir, n)); err != nil {
			http.NotFound(w, r)
			return
		}
	}
	label := "download"
	if len(names) == 1 {
		label = names[0]
	} else if dir != "" {
		label = path.Base(dir)
	}
	dav.SafeDownload(w, label+".zip")
	w.Header().Set("Content-Type", "application/zip")
	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, n := range names {
		h.zipTree(r, zw, id.User, dir, n)
	}
}

// zipSafeName refuses names made outside ncclone (straight on a mount's disk or in its bucket) that an unzip tool
// could turn into another path: a backslash is a separator on Windows, and . and .. are not names.
func zipSafeName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, `\`)
}

func (h *Handler) zipTree(r *http.Request, zw *zip.Writer, u *users.User, dir, rel string) {
	n, err := h.FS.Stat(r.Context(), u, path.Join(dir, rel))
	if err != nil {
		return
	}
	if n.Entry.IsDir {
		_, kids, err := h.FS.Children(r.Context(), u, path.Join(dir, rel))
		if err != nil {
			return
		}
		if len(kids) == 0 {
			zw.Create(rel + "/")
		}
		for _, k := range kids {
			if !zipSafeName(path.Base(k.ViewPath)) {
				continue
			}
			h.zipTree(r, zw, u, dir, path.Join(rel, path.Base(k.ViewPath)))
		}
		return
	}
	be, err := h.Files.Backend(r.Context(), n.Entry.StorageID)
	if err != nil {
		return
	}
	f, err := be.Open(r.Context(), n.Entry.Path)
	if err != nil {
		return
	}
	defer f.Close()
	if fw, err := zw.CreateHeader(&zip.FileHeader{Name: rel, Method: zip.Deflate, Modified: time.Unix(n.Entry.MTime, 0).UTC()}); err == nil {
		io.Copy(fw, f)
	}
}
