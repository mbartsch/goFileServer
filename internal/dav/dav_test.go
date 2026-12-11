package dav

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestParsePropfindLimitsAndDeduplicates(t *testing.T) {
	body := func(n int, name func(int) string) string {
		var b strings.Builder
		b.WriteString(`<d:propfind xmlns:d="DAV:"><d:prop>`)
		for i := 0; i < n; i++ {
			b.WriteString("<" + name(i) + "/>")
		}
		b.WriteString(`</d:prop></d:propfind>`)
		return b.String()
	}
	same, err := parsePropfind(strings.NewReader(body(5000, func(int) string { return "a" })))
	if err != nil || len(same) != 1 {
		t.Fatalf("5000 copies of one name: %d names, %v", len(same), err)
	}
	if _, err := parsePropfind(strings.NewReader(body(maxPropNames+1, func(i int) string { return "p" + strconv.Itoa(i) }))); !errors.Is(err, errTooManyProps) {
		t.Fatalf("too many distinct names accepted: %v", err)
	}
	if got, err := parsePropfind(strings.NewReader(body(maxPropNames, func(i int) string { return "p" + strconv.Itoa(i) }))); err != nil || len(got) != maxPropNames {
		t.Fatalf("exactly the limit: %d, %v", len(got), err)
	}
}
