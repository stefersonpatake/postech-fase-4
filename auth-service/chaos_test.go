package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChaosModeMakesValidateFail(t *testing.T) {
	app := &App{MasterKey: "master"}
	h := app.masterKeyAuthMiddleware(http.HandlerFunc(app.chaosHandler))

	req := httptest.NewRequest(http.MethodPost, "/admin/chaos", strings.NewReader(`{"enabled": true}`))
	req.Header.Set("Authorization", "Bearer master")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !chaosMode.Load() {
		t.Fatalf("esperava chaos ligado, status %d", rr.Code)
	}
	defer chaosMode.Store(false)

	v := httptest.NewRequest(http.MethodPost, "/validate", nil)
	v.Header.Set("Authorization", "Bearer qualquer")
	vr := httptest.NewRecorder()
	app.validateKeyHandler(vr, v)
	if vr.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500 com chaos ligado, veio %d", vr.Code)
	}
}

func TestChaosRequiresMasterKey(t *testing.T) {
	app := &App{MasterKey: "master"}
	h := app.masterKeyAuthMiddleware(http.HandlerFunc(app.chaosHandler))
	req := httptest.NewRequest(http.MethodPost, "/admin/chaos", strings.NewReader(`{"enabled": true}`))
	req.Header.Set("Authorization", "Bearer errada")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || chaosMode.Load() {
		t.Fatalf("esperava 403 e chaos desligado, status %d", rr.Code)
	}
}
