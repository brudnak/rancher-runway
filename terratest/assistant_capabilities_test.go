package test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

func TestAssistantCapabilitiesServesOfflineCatalogThroughNormalRoute(t *testing.T) {
	panel := &localControlPanel{token: "fixture-token"}
	mux := panel.handler()
	for _, tc := range []struct {
		method, token string
		code          int
	}{
		{http.MethodGet, "", http.StatusUnauthorized},
		{http.MethodGet, "fixture-token", http.StatusOK},
		{http.MethodPost, "fixture-token", http.StatusMethodNotAllowed},
	} {
		req := httptest.NewRequest(tc.method, "/api/assistant/capabilities", nil)
		req.Header.Set("X-Control-Panel-Token", tc.token)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != tc.code {
			t.Fatalf("%s = %d, want %d", tc.method, res.Code, tc.code)
		}
		if tc.code == http.StatusOK && (res.Body.String() != ui.RunwayCapabilitiesJSON || res.Header().Get("Content-Type") != "application/json; charset=utf-8") {
			t.Fatal("HTTP response differs from the offline discovery catalog")
		}
	}
}
