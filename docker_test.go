package main

import (
	"reflect"
	"testing"
)

func TestValidContainerIDRejectsNamesAndOptions(t *testing.T) {
	if !validContainerID("0123456789ab") || !validContainerID("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef") {
		t.Fatal("valid container IDs were rejected")
	}
	for _, id := range []string{"", "web", "-help", "../container", "0123456789g"} {
		if validContainerID(id) {
			t.Errorf("validContainerID(%q) = true", id)
		}
	}
}

func TestDockerActionArgsAreAllowlistedAndNeverForceRemove(t *testing.T) {
	id := "0123456789abcdef"
	for action, want := range map[string][]string{
		"start":   {"start", id},
		"stop":    {"stop", id},
		"restart": {"restart", id},
		"pause":   {"pause", id},
		"unpause": {"unpause", id},
		"remove":  {"rm", id},
	} {
		got, ok := dockerActionArgs(action, id)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("dockerActionArgs(%q) = %v, %t; want %v", action, got, ok, want)
		}
	}
	if _, ok := dockerActionArgs("exec", id); ok {
		t.Fatal("arbitrary docker exec action was accepted")
	}
}

func TestDockerImageReferencesAndIDsAreValidated(t *testing.T) {
	for _, image := range []string{"nginx:latest", "ghcr.io/acme/app:v1", "localhost:5000/team/app:tag"} {
		if !validDockerImageRef(image) {
			t.Errorf("validDockerImageRef(%q) = false", image)
		}
	}
	for _, image := range []string{"", "--help", "nginx;id", "name with spaces", "../secret", "foo//bar"} {
		if validDockerImageRef(image) {
			t.Errorf("validDockerImageRef(%q) = true", image)
		}
	}
	if !validDockerImageID("sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef") {
		t.Fatal("valid sha256 image ID was rejected")
	}
	if validDockerImageID("nginx:latest") {
		t.Fatal("image tag was accepted as an image ID")
	}
}

func TestDockerLogBufferCapsOutputWithoutShortWrites(t *testing.T) {
	buffer := &limitedBuffer{limit: 3}
	written, err := buffer.Write([]byte("12345"))
	if err != nil || written != 5 || buffer.String() != "123" {
		t.Fatalf("limited buffer = %q, %d, %v; want %q, 5, nil", buffer.String(), written, err, "123")
	}
}

func TestDockerInspectionRedactsEnvironmentValuesAndSecretArgs(t *testing.T) {
	if got := redactEnvironment([]string{"ZED=value", "API_TOKEN=hidden", "EMPTY="}); !reflect.DeepEqual(got, []string{"API_TOKEN=•••", "EMPTY=•••", "ZED=•••"}) {
		t.Fatalf("redactEnvironment() = %v", got)
	}
	got := redactDockerArgs([]string{"--token", "secret", "--mode=prod", "--password=hidden"})
	want := []string{"--token", "[REDACTED]", "--mode=prod", "--password=[REDACTED]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("redactDockerArgs() = %v, want %v", got, want)
	}
}
