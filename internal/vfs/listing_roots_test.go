package vfs

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A listing looks the roots up only under the path locks, and its folder ETag stays the one Stat gives.
func TestListingRootsLookupsAndETag(t *testing.T) {
	f := newFixture(t)
	mount := t.TempDir()
	_, err := f.s.Mkdir(f.ctx, f.a, "X")
	f.must(err)
	_, err = f.s.Mkdir(f.ctx, f.a, "X/in")
	f.must(err)
	_, err = f.s.Mkdir(f.ctx, f.b, "own")
	f.must(err)
	_, err = f.s.CreateShare(f.ctx, f.a, "X", "user", "bob", Read, 0, "")
	f.must(err)
	f.must(f.s.AddMount(f.ctx, "Team", mount, "user", "bob", false, false))

	// The ETag from Children equals the one from Stat, also after a file arrives on disk.
	for p, dir := range map[string]string{
		"own":  filepath.Join(f.s.Files.DataDir, "home", "bob", "own"),
		"":     filepath.Join(f.s.Files.DataDir, "home", "bob"),
		"Team": mount,
		"X/in": filepath.Join(f.s.Files.DataDir, "home", "alice", "X", "in"),
	} {
		var before string
		for _, added := range []bool{false, true} {
			if added {
				f.must(os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new"), 0o644))
			}
			n, _, err := f.s.Children(f.ctx, f.b, p)
			f.must(err)
			s, err := f.s.Stat(f.ctx, f.b, p)
			f.must(err)
			if n.Entry.ETag != s.Entry.ETag {
				t.Errorf("%q (file added %v): listing ETag %s, Stat %s", p, added, n.Entry.ETag, s.Entry.ETag)
			}
			if added && n.Entry.ETag == before {
				t.Errorf("%q: ETag did not change with the new file", p)
			}
			before = n.Entry.ETag
		}
	}

	// A per-user mount whose folder cannot be made logs one warning per roots lookup, which counts them.
	base := t.TempDir()
	f.must(os.WriteFile(filepath.Join(base, "bob"), nil, 0o644))
	f.must(f.s.AddMount(f.ctx, "Lost", base+"/{username}", "user", "bob", false, false))
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(old)
	_, _, err = f.s.Children(f.ctx, f.b, "own")
	f.must(err)
	if lookups := strings.Count(log.String(), "per-user mount skipped"); lookups != 2 {
		t.Fatalf("listing looked up the roots %d times, want 2\n%s", lookups, log.String())
	}
}
