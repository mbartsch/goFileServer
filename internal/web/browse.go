package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const browseLimit = 1000

type browseDir struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type browseResult struct {
	Path      string      `json:"path"`
	Parent    string      `json:"parent"`
	Dirs      []browseDir `json:"dirs"`
	Truncated bool        `json:"truncated"`
}

// browse lists the sub-folders of a server folder so an admin can pick one for a mount.
// The path is absolute; if it does not exist the nearest existing parent is shown.
// An empty path starts at the filesystem root, or on Windows at the list of drives.
// Only folder names are returned, never file names or contents.
func browse(p string) (*browseResult, error) {
	res := &browseResult{Dirs: []browseDir{}}
	if p == "" {
		if runtime.GOOS != "windows" {
			p = "/"
		} else {
			for c := 'A'; c <= 'Z'; c++ {
				d := string(c) + `:\`
				if _, err := os.Stat(d); err == nil {
					res.Dirs = append(res.Dirs, browseDir{d, d})
				}
			}
			return res, nil
		}
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return nil, os.ErrInvalid
	}
	for {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			break
		}
		up := filepath.Dir(p)
		if up == p {
			return nil, os.ErrNotExist
		}
		p = up
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	res.Path = p
	if up := filepath.Dir(p); up != p {
		res.Parent = up
	} else if runtime.GOOS == "windows" {
		res.Parent = "" // above a drive root: the drive list
	}
	for _, e := range entries {
		full := filepath.Join(p, e.Name())
		if fi, err := os.Stat(full); err != nil || !fi.IsDir() { // Stat follows links, so linked folders show too
			continue
		}
		if len(res.Dirs) == browseLimit {
			res.Truncated = true
			break
		}
		res.Dirs = append(res.Dirs, browseDir{e.Name(), full})
	}
	sort.Slice(res.Dirs, func(i, j int) bool { return strings.ToLower(res.Dirs[i].Name) < strings.ToLower(res.Dirs[j].Name) })
	return res, nil
}

func (h *Handler) adminBrowse(w http.ResponseWriter, r *http.Request) {
	if id := h.session(r); id == nil || !id.User.IsAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	res, err := browse(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, "cannot read that folder", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(res)
}
