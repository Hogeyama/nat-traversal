package stun

import (
	"fmt"
	"net"
	"time"

	"github.com/pion/stun/v3"
)

type Config struct {
	STUNServer string
	Timeout    time.Duration
}

var DefaultConfig = Config{
	STUNServer: "stunserver2025.stunprotocol.org:3478",
	Timeout:    5 * time.Second,
}

func GetIPv4AndAvailablePort() (string, int, error) {
	return GetIPv4AndAvailablePortWithConfig(DefaultConfig)
}

func GetIPv4AndAvailablePortWithConfig(cfg Config) (string, int, error) {
	stunServer := cfg.STUNServer

	remoteAddr, err := net.ResolveUDPAddr("udp", stunServer)
	if err != nil {
		return "", 0, fmt.Errorf("failed to resolve STUN server address: %w", err)
	}

	// UDPでSTUNサーバに接続
	conn, err := net.DialUDP("udp", nil, remoteAddr)
	if err != nil {
		return "", 0, fmt.Errorf("failed to connect to STUN server: %w", err)
	}
	defer conn.Close()

	// タイムアウト設定
	if err := conn.SetDeadline(time.Now().Add(cfg.Timeout)); err != nil {
		return "", 0, fmt.Errorf("failed to set deadline: %w", err)
	}

	// STUN Binding Request作成
	message := stun.MustBuild(stun.TransactionID, stun.BindingRequest)

	// 送信
	if _, err = conn.Write(message.Raw); err != nil {
		return "", 0, fmt.Errorf("failed to send STUN request: %w", err)
	}

	// 受信
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		return "", 0, fmt.Errorf("failed to read STUN response: %w", err)
	}

	// レスポンス解析
	var response stun.Message
	response.Raw = buf[:n]
	if err := response.Decode(); err != nil {
		return "", 0, fmt.Errorf("failed to decode STUN response: %w", err)
	}

	// XOR-MAPPED-ADDRESS取得
	var xorAddr stun.XORMappedAddress
	if err := xorAddr.GetFrom(&response); err != nil {
		return "", 0, fmt.Errorf("failed to get XOR-MAPPED-ADDRESS: %w", err)
	}

	return xorAddr.IP.String(), xorAddr.Port, nil
}

// GetIPv4FromLocalPort discovers external IP and port using a specific local UDP port
func GetIPv4FromLocalPort(localPort int) (string, int, error) {
	return GetIPv4FromLocalPortWithConfig(localPort, DefaultConfig)
}

func GetIPv4FromLocalPortWithConfig(localPort int, cfg Config) (string, int, error) {
	stunServer := cfg.STUNServer

	// UDPでSTUNサーバに接続（指定されたローカルポートを使用）
	localAddr := &net.UDPAddr{Port: localPort}
	remoteAddr, err := net.ResolveUDPAddr("udp", stunServer)
	if err != nil {
		return "", 0, fmt.Errorf("failed to resolve STUN server address: %w", err)
	}

	conn, err := net.DialUDP("udp", localAddr, remoteAddr)
	if err != nil {
		return "", 0, fmt.Errorf("failed to connect to STUN server: %w", err)
	}
	defer conn.Close()

	// タイムアウト設定
	if err := conn.SetDeadline(time.Now().Add(cfg.Timeout)); err != nil {
		return "", 0, fmt.Errorf("failed to set deadline: %w", err)
	}

	// STUN Binding Request作成
	message := stun.MustBuild(stun.TransactionID, stun.BindingRequest)

	// 送信
	if _, err = conn.Write(message.Raw); err != nil {
		return "", 0, fmt.Errorf("failed to send STUN request: %w", err)
	}

	// 受信
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		return "", 0, fmt.Errorf("failed to read STUN response: %w", err)
	}

	// レスポンス解析
	var response stun.Message
	response.Raw = buf[:n]
	if err := response.Decode(); err != nil {
		return "", 0, fmt.Errorf("failed to decode STUN response: %w", err)
	}

	// XOR-MAPPED-ADDRESS取得
	var xorAddr stun.XORMappedAddress
	if err := xorAddr.GetFrom(&response); err != nil {
		return "", 0, fmt.Errorf("failed to get XOR-MAPPED-ADDRESS: %w", err)
	}

	return xorAddr.IP.String(), xorAddr.Port, nil
}
