package dav

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestIfNotTokenDoesNotHold(t *testing.T) {
	r := httptest.NewRequest("PUT", "/", nil)
	r.Header.Set("If", "(Not <opaquelocktoken:a>) (<opaquelocktoken:b>)")
	held := heldTokens(r)
	if held["opaquelocktoken:a"] || !held["opaquelocktoken:b"] {
		t.Fatalf("held = %v", held)
	}
}

func TestLockFollowsMoveAndDropsOnDelete(t *testing.T) {
	var tab lockTable
	tab.m = map[string]*lock{}
	l := &lock{token: "t1", key: "alice/a", expires: time.Now().Add(time.Hour)}
	if !tab.add(l, nil) {
		t.Fatal("first lock refused")
	}
	if tab.add(&lock{token: "t2", key: "alice/a", expires: time.Now().Add(time.Hour)}, nil) {
		t.Fatal("second exclusive lock accepted")
	}
	tab.move("alice/a", "alice/b")
	if tab.blocked("alice/a", nil) || !tab.blocked("alice/b", nil) {
		t.Fatalf("after move: %+v", tab.m)
	}
	if tab.blocked("alice/b", map[string]bool{"t1": true}) {
		t.Fatal("move broke the token")
	}
	tab.drop("alice/b")
	if len(tab.m) != 0 {
		t.Fatalf("drop left %d locks", len(tab.m))
	}
}

func TestMTimeHeaderRejectsNaNAndHuge(t *testing.T) {
	for in, want := range map[string]int64{"1700000000.5": 1700000000, "NaN": 0, "1e30": 0, "-5": 0, "": 0} {
		r := httptest.NewRequest("PUT", "/", nil)
		r.Header.Set("X-OC-MTime", in)
		if got := mtimeHeader(r); got != want {
			t.Errorf("%q: got %d want %d", in, got, want)
		}
	}
}
