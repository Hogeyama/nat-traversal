package nattc

import (
	"context"
	"testing"
)

func TestNewProxyClient(t *testing.T) {
	targetFQDN := "test.example.com"
	
	client := NewProxyClient(targetFQDN)
	if client == nil {
		t.Fatal("expected non-nil proxy client")
	}

	if client.targetFQDN != targetFQDN {
		t.Errorf("expected targetFQDN %s, got %s", targetFQDN, client.targetFQDN)
	}
}

func TestRunProxyValidation(t *testing.T) {
	client := NewProxyClient("invalid-domain-that-should-not-exist.invalid")
	
	err := client.RunProxy(context.Background())
	if err == nil {
		t.Error("expected error for invalid target FQDN")
	}
}

func TestRunProxyEmptyFQDN(t *testing.T) {
	client := NewProxyClient("")
	
	err := client.RunProxy(context.Background())
	if err == nil {
		t.Error("expected error for empty target FQDN")
	}
}