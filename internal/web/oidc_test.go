package web

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"ncclone/internal/config"
)

func TestMapClaims(t *testing.T) {
	c := config.OIDCProvider{GroupsClaim: "groups", AdminGroups: []string{"ncc-admins"}, AdminClaim: "is_admin"}
	p, g, admin := mapClaims(c, map[string]any{"preferred_username": "ann", "name": "Ann", "email": "a@x.test", "groups": []any{"staff", "ncc-admins", 7}})
	if p.Username != "ann" || p.DisplayName != "Ann" || p.Email != "a@x.test" || !admin || !reflect.DeepEqual(g, []string{"staff", "ncc-admins"}) {
		t.Fatalf("got %+v %v %v", p, g, admin)
	}
	if _, _, admin = mapClaims(c, map[string]any{"groups": []any{"staff"}}); admin {
		t.Fatal("admin without admin group")
	}
	if _, _, admin = mapClaims(c, map[string]any{"is_admin": true}); !admin {
		t.Fatal("admin claim ignored")
	}
	if _, _, admin = mapClaims(c, map[string]any{"is_admin": "true"}); admin {
		t.Fatal("string admin claim accepted")
	}
	c.UsernameClaim = "upn"
	if p, _, _ = mapClaims(c, map[string]any{"upn": "ann@corp", "preferred_username": "x"}); p.Username != "ann@corp" {
		t.Fatalf("custom username claim ignored: %q", p.Username)
	}
}

func TestOIDCCallbackRequiresBrowserBoundState(t *testing.T) {
	env := browserServer(t, "")
	env.web.OIDC = []config.OIDCProvider{{ID: "idp", IssuerURL: "http://127.0.0.1:1", ClientID: "c"}}
	mux := http.NewServeMux()
	env.web.initOIDC(mux)
	for _, tc := range []struct{ name, url, cookie string }{
		{"no state", "/login/oidc/idp/callback", ""},
		{"state without cookie", "/login/oidc/idp/callback?state=abc&code=x", ""},
		{"cookie mismatch", "/login/oidc/idp/callback?state=abc&code=x", "other"},
		{"unknown provider", "/login/oidc/nope/callback?state=abc", "abc"},
	} {
		req := httptest.NewRequest("GET", tc.url, nil)
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: oidcCookie, Value: tc.cookie})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Fatalf("%s: got %d", tc.name, rec.Code)
		}
		if c := rec.Result().Cookies(); tc.name != "unknown provider" && (len(c) == 0 || c[0].MaxAge >= 0) {
			t.Fatalf("%s: state cookie not cleared", tc.name)
		}
	}
}
