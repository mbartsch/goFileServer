package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"ncclone/internal/files"
	"ncclone/internal/vfs"
)

func (h *Handler) registerLifecycle(mux *http.ServeMux) {
	mux.HandleFunc("GET /trash", h.trashPage)
	mux.HandleFunc("POST /trash/{id}/restore", h.trashRestore)
	mux.HandleFunc("POST /trash/{id}/purge", h.trashPurge)
	mux.HandleFunc("POST /trash/empty", h.trashEmpty)
	mux.HandleFunc("GET /versions", h.versionsPage)
	mux.HandleFunc("POST /versions/restore", h.versionRestore)
}

func when(unix int64) string { return time.Unix(unix, 0).UTC().Format("02 Jan 2006, 15:04") }

func (h *Handler) trashPage(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil {
		http.Redirect(w, r, h.basePath()+"/login", http.StatusSeeOther)
		return
	}
	items, err := h.FS.TrashItems(r.Context(), id.User)
	if err != nil {
		http.Error(w, "could not list trash", http.StatusInternalServerError)
		return
	}
	type row struct {
		ID                         int64
		Name, Where, Size, Deleted string
		IsDir                      bool
	}
	rows := make([]row, 0, len(items))
	for _, t := range items {
		rows = append(rows, row{ID: t.ID, Name: baseName(t.ViewPath), Where: t.ViewPath, Size: sizeText(t.Size), Deleted: when(t.DeletedAt), IsDir: t.IsDir})
	}
	h.render(w, http.StatusOK, "trash.html", map[string]any{"Active": "trash", "User": id.User, "Items": rows, "Message": r.URL.Query().Get("m")})
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

func (h *Handler) trashRestore(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil || !h.Auth.SameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		_, err = h.FS.RestoreTrash(r.Context(), id.User, n)
	}
	msg := "Restored."
	if err != nil {
		msg = "Could not restore: " + err.Error()
	}
	http.Redirect(w, r, h.basePath()+"/trash?"+url.Values{"m": {msg}}.Encode(), http.StatusSeeOther)
}

func (h *Handler) trashPurge(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil || !h.Auth.SameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		err = h.FS.PurgeTrash(r.Context(), id.User, n)
	}
	msg := "Deleted permanently."
	if err != nil {
		msg = "Could not delete: " + err.Error()
	}
	http.Redirect(w, r, h.basePath()+"/trash?"+url.Values{"m": {msg}}.Encode(), http.StatusSeeOther)
}

func (h *Handler) trashEmpty(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil || !h.Auth.SameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	msg := "Trash emptied."
	if err := h.FS.EmptyTrash(r.Context(), id.User); err != nil {
		msg = "Could not empty the trash: " + err.Error()
	}
	http.Redirect(w, r, h.basePath()+"/trash?"+url.Values{"m": {msg}}.Encode(), http.StatusSeeOther)
}

func (h *Handler) versionsPage(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil {
		http.Redirect(w, r, h.basePath()+"/login", http.StatusSeeOther)
		return
	}
	p := r.URL.Query().Get("path")
	n, vs, err := h.FS.Versions(r.Context(), id.User, p)
	if errors.Is(err, files.ErrNotExist) || errors.Is(err, files.ErrIsDir) || errors.Is(err, vfs.ErrForbidden) {
		h.render(w, http.StatusNotFound, "message.html", map[string]any{"Title": "No versions", "Text": "That file does not exist or has no version history."})
		return
	}
	if err != nil {
		http.Error(w, "could not list versions", http.StatusInternalServerError)
		return
	}
	type row struct {
		ID            int64
		Size, Created string
	}
	rows := make([]row, 0, len(vs))
	for _, v := range vs {
		rows = append(rows, row{ID: v.ID, Size: sizeText(v.Size), Created: when(v.CreatedAt)})
	}
	h.render(w, http.StatusOK, "versions.html", map[string]any{"Active": "files", "User": id.User, "Path": p, "Name": n.Entry.Name, "Items": rows, "Message": r.URL.Query().Get("m")})
}

func (h *Handler) versionRestore(w http.ResponseWriter, r *http.Request) {
	id := h.session(r)
	if id == nil || !h.Auth.SameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	p := r.FormValue("path")
	vid, err := strconv.ParseInt(r.FormValue("version"), 10, 64)
	if err == nil {
		err = h.FS.RestoreVersion(r.Context(), id.User, p, vid)
	}
	msg := "Version restored."
	if err != nil {
		msg = "Could not restore: " + err.Error()
	}
	http.Redirect(w, r, h.basePath()+"/versions?"+url.Values{"path": {p}, "m": {msg}}.Encode(), http.StatusSeeOther)
}
