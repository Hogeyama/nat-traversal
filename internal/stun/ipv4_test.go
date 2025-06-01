package stun

import (
	"net"
	"testing"
)

func TestGetIPv4AndAvailablePort(t *testing.T) {
	ip, port, err := GetIPv4AndAvailablePort()
	if err != nil {
		t.Skipf("STUN test requires network access: %v", err)
	}

	if ip == "" {
		t.Error("expected non-empty IP address")
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		t.Errorf("invalid IP address format: %s", ip)
	}

	if parsedIP.To4() == nil {
		t.Errorf("expected IPv4 address, got: %s", ip)
	}

	if port <= 0 || port > 65535 {
		t.Errorf("invalid port number: %d", port)
	}
}

func TestGetIPv4FromLocalPort(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(0, 0, 0, 0), Port: 0})
	if err != nil {
		t.Fatalf("failed to create UDP listener: %v", err)
	}
	defer listener.Close()

	localPort := listener.LocalAddr().(*net.UDPAddr).Port

	ip, port, err := GetIPv4FromLocalPort(localPort)
	if err != nil {
		t.Skipf("STUN test requires network access: %v", err)
	}

	if ip == "" {
		t.Error("expected non-empty IP address")
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		t.Errorf("invalid IP address format: %s", ip)
	}

	if parsedIP.To4() == nil {
		t.Errorf("expected IPv4 address, got: %s", ip)
	}

	if port <= 0 || port > 65535 {
		t.Errorf("invalid port number: %d", port)
	}
}

func TestGetIPv4FromLocalPortInvalidPort(t *testing.T) {
	_, _, err := GetIPv4FromLocalPort(99999)
	if err == nil {
		t.Error("expected error for invalid port")
	}
}