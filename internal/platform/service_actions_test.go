package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidServiceActionAllowlist(t *testing.T) {
	for _, action := range []string{"start", "stop", "restart", "enable", "disable"} {
		if !validServiceAction(action) {
			t.Errorf("validServiceAction(%q) = false", action)
		}
	}
	for _, action := range []string{"", "status", "daemon-reload", "start;reboot", "--help"} {
		if validServiceAction(action) {
			t.Errorf("validServiceAction(%q) = true, want false", action)
		}
	}
}

func TestValidSystemdServiceName(t *testing.T) {
	for _, name := range []string{"ssh.service", "foo@bar.service", "systemd-resolved.service"} {
		if !validSystemdServiceName(name) {
			t.Errorf("validSystemdServiceName(%q) = false", name)
		}
	}
	for _, name := range []string{"", "-service.service", "../ssh.service", "ssh.service;reboot", "ssh.service/", "ssh.socket"} {
		if validSystemdServiceName(name) {
			t.Errorf("validSystemdServiceName(%q) = true, want false", name)
		}
	}
}

func TestSameOriginForServiceActions(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/services/ssh.service/actions", nil)
	request.Host = "127.0.0.1:4173"
	request.Header.Set("Origin", "http://127.0.0.1:4173")
	if !sameOriginRequest(request) {
		t.Fatal("same-origin request was rejected")
	}
	request.Header.Set("Origin", "http://attacker.example")
	if sameOriginRequest(request) {
		t.Fatal("cross-origin request was accepted")
	}
	request.Header.Del("Origin")
	if sameOriginRequest(request) {
		t.Fatal("request without an Origin was accepted")
	}
}

func TestServiceActionHandlerRequiresConfirmation(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/services/ssh.service/actions", strings.NewReader(`{"action":"restart","confirm":false}`))
	request.SetPathValue("unit", "ssh.service")
	request.Host = "127.0.0.1:4173"
	request.Header.Set("Origin", "http://127.0.0.1:4173")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	serviceActionHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}

func TestServiceActionHandlerRejectsInvalidActionBeforeExecution(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/services/ssh.service/actions", strings.NewReader(`{"action":"daemon-reload","confirm":true}`))
	request.SetPathValue("unit", "ssh.service")
	request.Host = "127.0.0.1:4173"
	request.Header.Set("Origin", "http://127.0.0.1:4173")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	serviceActionHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}
