package auth

import (
	"net/netip"
	"strings"
	"testing"
)

func TestThrottleKeysGroupIPv6By64AndHashNames(t *testing.T) {
	a, b := netip.MustParseAddr("2001:db8:1:2::1"), netip.MustParseAddr("2001:db8:1:2::ffff")
	if ipKey(a) != ipKey(b) {
		t.Fatalf("addresses in one /64 counted apart: %s %s", ipKey(a), ipKey(b))
	}
	if ipKey(netip.MustParseAddr("192.0.2.7")) != "192.0.2.7" {
		t.Fatal("IPv4 changed")
	}
	if UserKey("192.0.2.7", "Alice") != UserKey("192.0.2.7", "alice") {
		t.Fatal("names are case-sensitive")
	}
	long := strings.Repeat("x", 5000)
	if strings.Contains(UserKey("192.0.2.7", long), "xxxx") {
		t.Fatal("raw name in key")
	}
}
