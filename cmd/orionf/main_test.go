package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeadersAllowsLocalHostAndBlocksOtherHosts(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	local := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/", nil)
	local.Host = "127.0.0.1:4173"
	localResponse := httptest.NewRecorder()
	handler.ServeHTTP(localResponse, local)
	if localResponse.Code != http.StatusNoContent {
		t.Fatalf("local host status = %d, want %d", localResponse.Code, http.StatusNoContent)
	}
	if localResponse.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("security headers missing X-Frame-Options")
	}

	remote := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	remote.Host = "example.test"
	remoteResponse := httptest.NewRecorder()
	handler.ServeHTTP(remoteResponse, remote)
	if remoteResponse.Code != http.StatusMisdirectedRequest {
		t.Fatalf("remote host status = %d, want %d", remoteResponse.Code, http.StatusMisdirectedRequest)
	}
}
