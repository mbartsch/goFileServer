package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEndpointHidesNames(t *testing.T) {
	for p, want := range map[string]string{
		"/remote.php/dav/files/alice/secret/plan.txt": "dav files",
		"/remote.php/dav/trashbin/alice/trash":        "dav",
		"/ocs/v2.php/cloud/user":                      "ocs",
		"/s/abc123":                                   "public link",
		"/":                                           "web home",
		"/admin/users/7":                              "web admin",
	} {
		if got := endpoint(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}

func TestSetupIsOffWithoutEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")
	shutdown, err := Setup(context.Background())
	if err != nil || Enabled() || shutdown(context.Background()) != nil {
		t.Fatalf("enabled without an endpoint: %v", err)
	}
}

func TestMiddlewarePassesRequests(t *testing.T) {
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
	if w.Code != http.StatusTeapot {
		t.Fatalf("status %d", w.Code)
	}
}
