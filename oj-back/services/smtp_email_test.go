package services

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// generateTestCertificate generates a self-signed TLS certificate for testing.
func generateTestCertificate(t *testing.T) tls.Certificate {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"SUST-OJ-Test"},
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("failed to create certificate: %v", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("failed to load key pair: %v", err)
	}

	return cert
}

type MockSMTPServer struct {
	listener     net.Listener
	tlsConfig    *tls.Config
	advertiseTLS bool
	lastMessage  string
	commands     []string
}

func startMockSMTPServer(t *testing.T, advertiseTLS bool, isSSL bool) *MockSMTPServer {
	cert := generateTestCertificate(t)
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
	}

	var l net.Listener
	var err error
	if isSSL {
		l, err = tls.Listen("tcp", "127.0.0.1:0", tlsConfig)
	} else {
		l, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Fatalf("failed to start mock listener: %v", err)
	}

	server := &MockSMTPServer{
		listener:     l,
		tlsConfig:    tlsConfig,
		advertiseTLS: advertiseTLS,
	}

	go server.acceptConnections(t, isSSL)

	return server
}

func (s *MockSMTPServer) Port() int {
	return s.listener.Addr().(*net.TCPAddr).Port
}

func (s *MockSMTPServer) Close() {
	_ = s.listener.Close()
}

func (s *MockSMTPServer) acceptConnections(t *testing.T, isSSL bool) {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return // listener closed
		}
		go s.handleConnection(conn, isSSL)
	}
}

func (s *MockSMTPServer) handleConnection(conn net.Conn, isSSL bool) {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	// SMTP Greeting
	writer.WriteString("220 smtp.example.com ESMTP\r\n")
	writer.Flush()

	activeConn := conn

	for {
		line, _, err := reader.ReadLine()
		if err != nil {
			return
		}
		cmdLine := string(line)
		parts := strings.Fields(cmdLine)
		if len(parts) == 0 {
			continue
		}
		cmd := strings.ToUpper(parts[0])
		s.commands = append(s.commands, cmd)

		switch cmd {
		case "EHLO", "HELO":
			if s.advertiseTLS && !isSSL {
				writer.WriteString("250-smtp.example.com\r\n250 STARTTLS\r\n")
			} else {
				writer.WriteString("250 smtp.example.com\r\n")
			}
			writer.Flush()
		case "STARTTLS":
			writer.WriteString("220 Ready to start TLS\r\n")
			writer.Flush()

			// Upgrade to TLS server
			tlsConn := tls.Server(activeConn, s.tlsConfig)
			err = tlsConn.Handshake()
			if err != nil {
				return
			}
			activeConn = tlsConn
			reader = bufio.NewReader(tlsConn)
			writer = bufio.NewWriter(tlsConn)
		case "AUTH":
			writer.WriteString("235 Authentication successful\r\n")
			writer.Flush()
		case "MAIL":
			writer.WriteString("250 2.1.0 OK\r\n")
			writer.Flush()
		case "RCPT":
			writer.WriteString("250 2.1.5 OK\r\n")
			writer.Flush()
		case "DATA":
			writer.WriteString("354 Start mail input; end with <CRLF>.<CRLF>\r\n")
			writer.Flush()

			// Read data body
			var bodyLines []string
			for {
				dataLine, _, err := reader.ReadLine()
				if err != nil {
					return
				}
				if string(dataLine) == "." {
					break
				}
				bodyLines = append(bodyLines, string(dataLine))
			}
			s.lastMessage = strings.Join(bodyLines, "\n")
			writer.WriteString("250 2.0.0 OK: queued\r\n")
			writer.Flush()
		case "QUIT":
			writer.WriteString("221 2.0.0 Service closing transmission channel\r\n")
			writer.Flush()
			return
		default:
			writer.WriteString("500 Syntax error, command unrecognized\r\n")
			writer.Flush()
		}
	}
}

func TestSMTPEmailImplicitTLS(t *testing.T) {
	server := startMockSMTPServer(t, false, true)
	defer server.Close()

	// Configure SMTPEmailService with port 465 to trigger Implicit TLS (SMTPS),
	// but use a custom DialContext to redirect to our local mock server.
	svc := NewSMTPEmailService("127.0.0.1", 465, "user", "pass", "sender@example.com")
	svc.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", server.Port()))
	}

	err := svc.SendSignupOTP("to@example.com", "123456")
	if err != nil {
		t.Fatalf("SendSignupOTP failed over Implicit TLS (Port 465): %v", err)
	}

	if !strings.Contains(server.lastMessage, "123456") {
		t.Errorf("expected S3 message to contain OTP code, got: %s", server.lastMessage)
	}
}

func TestSMTPEmailExplicitStartTLS(t *testing.T) {
	server := startMockSMTPServer(t, true, false)
	defer server.Close()

	svc := NewSMTPEmailService("127.0.0.1", server.Port(), "user", "pass", "sender@example.com")
	err := svc.SendSignupOTP("to@example.com", "654321")
	if err != nil {
		t.Fatalf("SendSignupOTP failed over Explicit STARTTLS: %v", err)
	}

	if !strings.Contains(server.lastMessage, "654321") {
		t.Errorf("expected S3 message to contain OTP code, got: %s", server.lastMessage)
	}
}

func TestSMTPEmailRefusesUnencryptedRemote(t *testing.T) {
	server := startMockSMTPServer(t, false, false)
	defer server.Close()

	// Configure SMTPEmailService with a remote host so PlainAuth security triggers,
	// but use custom DialContext to redirect it to our local mock server.
	svc := NewSMTPEmailService("smtp.remote.invalid", server.Port(), "user", "pass", "sender@example.com")
	svc.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", server.Port()))
	}

	err := svc.SendSignupOTP("to@example.com", "111111")
	if err == nil {
		t.Fatalf("expected SendSignupOTP to fail over unencrypted remote SMTP server, but it succeeded")
	}

	expectedErr := "does not advertise STARTTLS; PlainAuth refuses to send credentials over unencrypted connection"
	if !strings.Contains(err.Error(), expectedErr) {
		t.Errorf("expected error to complain about STARTTLS and PlainAuth safety, got: %v", err)
	}
}
