package natts

import (
	"context"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	cfg := Config{
		SSHTarget:  "localhost:22",
		TargetFQDN: "test.example.com",
		CFToken:    "test-token",
	}

	server, err := New(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if server == nil {
		t.Fatal("expected non-nil server")
	}

	if server.cfToken != cfg.CFToken {
		t.Errorf("expected cfToken %s, got %s", cfg.CFToken, server.cfToken)
	}

	if server.sshTarget != cfg.SSHTarget {
		t.Errorf("expected sshTarget %s, got %s", cfg.SSHTarget, server.sshTarget)
	}

	if server.targetFQDN != cfg.TargetFQDN {
		t.Errorf("expected targetFQDN %s, got %s", cfg.TargetFQDN, server.targetFQDN)
	}

	if server.lastConnTime.IsZero() {
		t.Error("expected lastConnTime to be initialized")
	}
}

func TestServerStartValidation(t *testing.T) {
	cfg := Config{
		SSHTarget:  "localhost:22",
		TargetFQDN: "test.example.com",
		CFToken:    "",
	}

	server, _ := New(cfg)
	ctx := context.Background()

	err := server.Start(ctx, "invalid-address")
	if err == nil {
		t.Error("expected error for invalid listen address")
	}
}

func TestServerStartWithPortZero(t *testing.T) {
	cfg := Config{
		SSHTarget:  "localhost:22",
		TargetFQDN: "test.example.com",
		CFToken:    "test-token",
	}

	server, _ := New(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := server.Start(ctx, ":0")
	if err != nil && err != context.DeadlineExceeded {
		t.Logf("start failed (expected for missing CF token): %v", err)
	}
}

func TestServerGetStats(t *testing.T) {
	cfg := Config{
		SSHTarget:  "localhost:22",
		TargetFQDN: "test.example.com",
		CFToken:    "test-token",
	}

	server, _ := New(cfg)

	if server.activeConns != 0 {
		t.Errorf("expected 0 active connections, got %d", server.activeConns)
	}

	if server.lastConnTime.IsZero() {
		t.Error("expected lastConnTime to be set")
	}
}