package vfs

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestUpdateS3Keys(t *testing.T) {
	f := newFixture(t)
	// A bucket that knows one access key, and can refuse writes or deletes.
	refuse := ""
	var writes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.Contains(r.Header.Get("Authorization"), "Credential=NEWACCESSKEY5678/"):
			w.WriteHeader(http.StatusForbidden)
		case r.Method == refuse:
			w.WriteHeader(http.StatusForbidden)
		case r.Method == http.MethodHead && slices.Contains(writes, r.URL.Path):
			w.Header().Set("ETag", `"x"`)
			w.Header().Set("Last-Modified", "Sat, 26 Dec 2026 12:00:00 GMT")
			w.Header().Set("Content-Length", "2")
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut:
			writes = append(writes, r.URL.Path)
			w.Header().Set("ETag", `"x"`)
		case r.Method == http.MethodPost: // deletes go in batches
			w.Write([]byte(`<DeleteResult></DeleteResult>`))
		default:
			w.Write([]byte(`<ListBucketResult><Name>bucket</Name><IsTruncated>false</IsTruncated></ListBucketResult>`))
		}
	}))
	defer srv.Close()
	f.must(f.s.AddS3Mount(f.ctx, "Cloud", S3Mount{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Bucket: "bucket", Region: "us-east-1",
		PathStyle: true, AccessKey: "OLDACCESSKEY1234", SecretKey: "old-secret-key-abcd"}, "all", "", false, false))
	mount := func() Mount {
		t.Helper()
		ms, err := f.s.Mounts(f.ctx)
		f.must(err)
		return ms[0]
	}
	m := mount()
	if m.AccessKey != "******1234" || m.SecretKey != "******abcd" {
		t.Fatalf("masked keys: %q %q", m.AccessKey, m.SecretKey)
	}
	if _, err := f.s.Files.Backend(f.ctx, m.StorageID); err != nil { // an open backend holds the old keys
		t.Fatal(err)
	}
	for _, keys := range [][2]string{{"", " "}, {"WRONGACCESSKEY99", ""}} {
		if err := f.s.UpdateS3Keys(f.ctx, m.ID, keys[0], keys[1]); err == nil {
			t.Fatalf("%q accepted", keys)
		}
	}
	if got := mount(); got != m {
		t.Fatalf("a refused change was saved: %+v", got)
	}
	for method, want := range map[string]string{http.MethodPut: "cannot be written", http.MethodPost: "cannot delete"} {
		refuse = method
		if err := f.s.UpdateS3Keys(f.ctx, m.ID, "NEWACCESSKEY5678", ""); err == nil || !strings.Contains(err.Error(), want) || mount() != m {
			t.Fatalf("%s refused: keys saved (%v)", refuse, err)
		}
	}
	// A read-only mount needs no write access, but a mirror or tier destination does.
	writes, refuse = nil, http.MethodPut
	if err := f.s.UpdateMount(f.ctx, m.ID, "Cloud", "", "all", "", true, true); !errors.Is(err, errReadOnlySLM) {
		t.Fatalf("a read-only mirror or tier destination was accepted: %v", err)
	}
	if err := f.s.AddMount(f.ctx, "Backup", t.TempDir(), "all", "", true, true); !errors.Is(err, errReadOnlySLM) {
		t.Fatalf("a new read-only mirror or tier destination was accepted: %v", err)
	}
	f.must(f.s.UpdateMount(f.ctx, m.ID, "Cloud", "", "all", "", false, true))
	_, err := f.d.Exec(f.ctx, `UPDATE mounts SET read_only = TRUE WHERE id = ?`, m.ID) // from an older version
	f.must(err)
	if err := f.s.UpdateS3Keys(f.ctx, m.ID, "NEWACCESSKEY5678", ""); err == nil {
		t.Fatal("a mirror or tier destination took keys that cannot write")
	}
	f.must(f.s.UpdateMount(f.ctx, m.ID, "Cloud", "", "all", "", true, false))
	f.must(f.s.UpdateS3Keys(f.ctx, m.ID, "NEWACCESSKEY5678", ""))
	if len(writes) != 0 {
		t.Fatalf("a read-only mount was written to: %v", writes)
	}
	refuse = ""
	f.must(f.s.UpdateMount(f.ctx, m.ID, "Cloud", "", "all", "", false, false))
	f.must(f.s.UpdateS3Keys(f.ctx, m.ID, " NEWACCESSKEY5678 ", ""))
	if len(writes) != 1 || !strings.HasPrefix(writes[0], "/bucket/.ncc/key-check-") {
		t.Fatalf("test objects: %v", writes)
	}
	if got := mount(); got.AccessKey != "******5678" || got.SecretKey != "******abcd" || got.StorageID != m.StorageID || got.Where != m.Where {
		t.Fatalf("after the change: %+v", got)
	}
	be, err := f.s.Files.Backend(f.ctx, m.StorageID)
	f.must(err)
	if _, err := be.List(f.ctx, ""); err != nil {
		t.Fatalf("the open backend still has the old keys: %v", err)
	}

	f.must(f.s.AddMount(f.ctx, "Local", t.TempDir(), "all", "", false, false))
	ms, err := f.s.Mounts(f.ctx)
	f.must(err)
	for _, m := range ms {
		if m.Kind == "local" && f.s.UpdateS3Keys(f.ctx, m.ID, "NEWACCESSKEY5678", "x") == nil {
			t.Fatal("a local mount took S3 keys")
		}
	}
	for in, want := range map[string]string{"": "", "short-key": "******", "123456789012": "******9012"} {
		if got := maskKey(in); got != want {
			t.Errorf("maskKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// A source migration keeps a copy of the settings of both storages.
func TestUpdateS3KeysDuringSourceMigration(t *testing.T) {
	f := newFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`<ListBucketResult><Name>bucket</Name><IsTruncated>false</IsTruncated></ListBucketResult>`))
	}))
	defer srv.Close()
	f.must(f.s.AddS3Mount(f.ctx, "Cloud", S3Mount{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Bucket: "bucket", Region: "us-east-1",
		PathStyle: true, AccessKey: "OLDACCESSKEY1234", SecretKey: "old-secret-key-abcd"}, "all", "", true, false))
	ms, err := f.s.Mounts(f.ctx)
	f.must(err)
	sid := ms[0].StorageID
	config := func() (raw string) {
		t.Helper()
		f.must(f.d.QueryRow(f.ctx, `SELECT config FROM storages WHERE id = ?`, sid).Scan(&raw))
		return raw
	}
	_, err = f.d.Exec(f.ctx, `INSERT INTO slm_policies (id, revision, priority, action) VALUES (900, 1, 0, 'tier')`)
	f.must(err)
	add := `INSERT INTO slm_source_migrations (id, policy_id, source_storage_id, target_storage_id, policy_revision, source_kind, source_config, replacement_kind, replacement_config, state, created_at, updated_at)
		VALUES (?, 900, ?, ?, 1, 's3', ?, 's3', ?, 'running', 1, 1)`
	_, err = f.d.Exec(f.ctx, add, 1, sid, f.a.HomeStorageID, config(), `{}`)
	f.must(err)
	_, err = f.d.Exec(f.ctx, add, 2, f.a.HomeStorageID, sid, `{}`, `{"Bucket":"bucket","Prefix":"deep","AccessKey":"OLDACCESSKEY1234","SecretKey":"old-secret-key-abcd"}`)
	f.must(err)

	before := config()
	if err := f.s.UpdateS3Keys(f.ctx, ms[0].ID, "NEWACCESSKEY5678", ""); err == nil || !strings.Contains(err.Error(), "migration") || config() != before {
		t.Fatalf("keys changed during a running migration: %v", err)
	}
	_, err = f.d.Exec(f.ctx, `UPDATE slm_source_migrations SET state = 'blocked'`)
	f.must(err)
	f.must(f.s.UpdateS3Keys(f.ctx, ms[0].ID, "NEWACCESSKEY5678", ""))
	var source, replacement string
	f.must(f.d.QueryRow(f.ctx, `SELECT source_config FROM slm_source_migrations WHERE id = 1`).Scan(&source))
	f.must(f.d.QueryRow(f.ctx, `SELECT replacement_config FROM slm_source_migrations WHERE id = 2`).Scan(&replacement))
	if source != config() || source == before { // the switch-over compares them
		t.Fatal("the migration does not know the new source settings")
	}
	if !strings.Contains(replacement, "NEWACCESSKEY5678") || !strings.Contains(replacement, `"Prefix":"deep"`) || strings.Contains(replacement, "OLDACCESSKEY") {
		t.Fatal("the migration would put the old keys back")
	}
}
