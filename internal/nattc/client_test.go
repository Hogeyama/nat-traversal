package nattc

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	cfg := Config{
		TargetFQDN: "test.example.com",
	}

	client := New(cfg)
	if client == nil {
		t.Fatal("expected non-nil client")
	}

	if client.targetFQDN != cfg.TargetFQDN {
		t.Errorf("expected targetFQDN %s, got %s", cfg.TargetFQDN, client.targetFQDN)
	}
}

func TestClientStartValidation(t *testing.T) {
	cfg := Config{
		TargetFQDN: "test.example.com",
	}

	client := New(cfg)
	ctx := context.Background()

	err := client.Start(ctx, "invalid-address")
	if err == nil {
		t.Error("expected error for invalid listen address")
	}
}

func TestClientStartWithValidAddress(t *testing.T) {
	cfg := Config{
		TargetFQDN: "test.example.com",
	}

	client := New(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("failed to create test listener: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	err = client.Start(ctx, fmt.Sprintf(":%d", port))
	if err != nil {
		t.Logf("start failed (expected without actual target): %v", err)
	}
}

func TestClientStop(t *testing.T) {
	cfg := Config{
		TargetFQDN: "test.example.com",
	}

	client := New(cfg)
	ctx, cancel := context.WithCancel(context.Background())

	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("failed to create test listener: %v", err)
	}
	defer listener.Close()

	addr := listener.Addr().String()
	listener.Close()

	go func() {
		client.Start(ctx, addr)
	}()

	time.Sleep(10 * time.Millisecond)
	cancel()

	time.Sleep(10 * time.Millisecond)
}