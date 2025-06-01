package dns

import (
	"net"
	"strings"
	"testing"
)

func TestResolveTarget(t *testing.T) {
	t.Run("invalid FQDN", func(t *testing.T) {
		_, err := ResolveTarget("invalid-domain-that-should-not-exist.invalid")
		if err == nil {
			t.Error("expected error for invalid domain")
		}
	})

	t.Run("domain without TXT record", func(t *testing.T) {
		_, err := ResolveTarget("google.com")
		if err == nil {
			t.Error("expected error for domain without kcp-port TXT record")
		}
		if !strings.Contains(err.Error(), "no port found in TXT records") {
			t.Errorf("unexpected error message: %v", err)
		}
	})
}

func TestResolveTargetValidation(t *testing.T) {
	testCases := []struct {
		name        string
		fqdn        string
		expectError bool
		errorMsg    string
	}{
		{
			name:        "empty FQDN",
			fqdn:        "",
			expectError: true,
			errorMsg:    "failed to lookup IP",
		},
		{
			name:        "malformed FQDN",
			fqdn:        "..invalid..",
			expectError: true,
			errorMsg:    "failed to lookup IP",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveTarget(tc.fqdn)
			if tc.expectError {
				if err == nil {
					t.Error("expected error but got none")
				} else if !strings.Contains(err.Error(), tc.errorMsg) {
					t.Errorf("expected error containing '%s', got: %v", tc.errorMsg, err)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			}
		})
	}
}

func TestValidateHostPort(t *testing.T) {
	testCases := []struct {
		name     string
		ip       string
		port     string
		expected string
	}{
		{
			name:     "IPv4 with port",
			ip:       "192.168.1.1",
			port:     "8080",
			expected: "192.168.1.1:8080",
		},
		{
			name:     "IPv6 with port",
			ip:       "2001:db8::1",
			port:     "8080",
			expected: "[2001:db8::1]:8080",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := net.JoinHostPort(tc.ip, tc.port)
			if result != tc.expected {
				t.Errorf("expected %s, got %s", tc.expected, result)
			}
		})
	}
}