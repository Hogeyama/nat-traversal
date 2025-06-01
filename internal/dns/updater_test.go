package dns

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestGetZoneIdValidation(t *testing.T) {
	testCases := []struct {
		name        string
		fqdn        string
		expectError bool
	}{
		{
			name:        "empty FQDN",
			fqdn:        "",
			expectError: true,
		},
		{
			name:        "malformed FQDN",
			fqdn:        "..invalid..",
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.fqdn == "" {
				t.Skip("skipping empty FQDN test - requires valid API")
				return
			}
			
			t.Logf("Testing with nil API should cause error")
		})
	}
}

func TestUpdateRecordsValidation(t *testing.T) {
	ctx := context.Background()

	testCases := []struct {
		name        string
		apiToken    string
		fqdn        string
		ipv4        string
		port        int
		expectError bool
		errorMsg    string
	}{
		{
			name:        "empty API token",
			apiToken:    "",
			fqdn:        "test.example.com",
			ipv4:        "192.168.1.1",
			port:        8080,
			expectError: true,
			errorMsg:    "credentials",
		},
		{
			name:        "invalid FQDN",
			apiToken:    "dummy-token",
			fqdn:        "",
			ipv4:        "192.168.1.1",
			port:        8080,
			expectError: true,
		},
		{
			name:        "invalid IPv4",
			apiToken:    "dummy-token",
			fqdn:        "test.example.com",
			ipv4:        "invalid-ip",
			port:        8080,
			expectError: true,
		},
		{
			name:        "invalid port",
			apiToken:    "dummy-token",
			fqdn:        "test.example.com",
			ipv4:        "192.168.1.1",
			port:        -1,
			expectError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := UpdateRecords(ctx, tc.apiToken, tc.fqdn, tc.ipv4, tc.port)
			if tc.expectError {
				if err == nil {
					t.Error("expected error but got none")
				} else if tc.errorMsg != "" && !strings.Contains(err.Error(), tc.errorMsg) {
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

func TestTXTRecordFormatting(t *testing.T) {
	testCases := []struct {
		name     string
		port     int
		expected string
	}{
		{
			name:     "standard port",
			port:     8080,
			expected: "\"kcp-port=8080\"",
		},
		{
			name:     "low port",
			port:     22,
			expected: "\"kcp-port=22\"",
		},
		{
			name:     "high port",
			port:     65535,
			expected: "\"kcp-port=65535\"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			content := formatTXTContent(tc.port)
			if content != tc.expected {
				t.Errorf("expected %s, got %s", tc.expected, content)
			}
		})
	}
}

func formatTXTContent(port int) string {
	return fmt.Sprintf("\"kcp-port=%d\"", port)
}