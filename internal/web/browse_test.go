package web

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowse(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"b", "A", "sub/deep"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	r, err := browse(root)
	if err != nil || r.Path != root || len(r.Dirs) != 3 || r.Dirs[0].Name != "A" || r.Dirs[2].Name != "sub" || r.Parent != filepath.Dir(root) {
		t.Fatalf("browse root: %+v %v", r, err)
	}
	for _, d := range r.Dirs {
		if d.Name == "file.txt" {
			t.Fatal("a file was listed")
		}
	}
	// A typed path that does not exist falls back to the nearest existing parent.
	if r, err := browse(filepath.Join(root, "sub", "nope", "x")); err != nil || r.Path != filepath.Join(root, "sub") {
		t.Fatalf("fallback: %+v %v", r, err)
	}
	if _, err := browse("relative/dir"); err == nil {
		t.Fatal("relative path accepted")
	}
	if r, err := browse(""); err != nil || len(r.Dirs) == 0 {
		t.Fatalf("start list: %+v %v", r, err)
	}
}

func TestBrowseNeedsAdmin(t *testing.T) {
	e := browserServer(t, "")
	if w := e.request("GET", "/admin/browse?path="+t.TempDir(), nil, false); w.Code != http.StatusForbidden {
		t.Fatalf("anonymous browse: %d", w.Code)
	}
	if w := e.request("GET", "/admin/browse?path="+t.TempDir(), nil, true); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin browse: %d", w.Code)
	}
	if err := e.users.Update(context.Background(), e.user.ID, "Alice", "", true, false, -1); err != nil {
		t.Fatal(err)
	}
	w := e.request("GET", "/admin/browse?path="+t.TempDir(), nil, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "json") {
		t.Fatalf("admin browse: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	sub := t.TempDir()
	if err := os.Mkdir(filepath.Join(sub, "kid"), 0o750); err != nil {
		t.Fatal(err)
	}
	// The script reads these exact JSON keys.
	body := e.request("GET", "/admin/browse?path="+sub, nil, true).Body.String()
	if !strings.Contains(body, `"name":"kid"`) || !strings.Contains(body, `"path":`) || !strings.Contains(body, `"parent":`) {
		t.Fatalf("browse JSON keys: %s", body)
	}
	if w := e.request("GET", "/admin/browse?path=relative", nil, true); w.Code != http.StatusBadRequest {
		t.Fatalf("relative path: %d", w.Code)
	}
	if w := e.request("GET", "/static/admin.js", nil, false); w.Code != http.StatusOK {
		t.Fatalf("admin.js: %d", w.Code)
	}
}
