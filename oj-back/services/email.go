package services

import (
	"log/slog"
	"sync"
)

// EmailService defines the interface for sending emails.
type EmailService interface {
	SendSignupOTP(to string, otp string) error
	SendPasswordResetOTP(to string, otp string) error
	SendStudentVerificationOTP(to string, otp string) error
	SendEmailChangeOTP(to string, otp string) error
	SendAdminUserCreatedEmail(to string, password string) error
}

// CurrentEmailService is the globally configured email service.
var CurrentEmailService EmailService = NewConsoleEmailService()

// InitEmailService initializes the global email service.
func InitEmailService(host string, port int, username, password, sender string) {
	if host != "" {
		CurrentEmailService = NewSMTPEmailService(host, port, username, password, sender)
		slog.Info("✉️ SMTP Email Service initialized", "host", host, "port", port, "sender", sender)
	} else {
		CurrentEmailService = NewConsoleEmailService()
		slog.Info("✉️ Console Email Service initialized (Emails will print to stdout)")
	}
}

// ConsoleEmailService is an EmailService implementation that logs emails to standard output
// and keeps track of sent OTPs in memory for integration testing.
type ConsoleEmailService struct {
	mu       sync.RWMutex
	lastOTPs map[string]string // key format: "email:purpose"
}

// NewConsoleEmailService creates a new ConsoleEmailService.
func NewConsoleEmailService() *ConsoleEmailService {
	return &ConsoleEmailService{
		lastOTPs: make(map[string]string),
	}
}

// GetLastOTP retrieves the last sent raw OTP for a given email and purpose.
func (s *ConsoleEmailService) GetLastOTP(email, purpose string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastOTPs[email+":"+purpose]
}

// SendSignupOTP logs the Signup OTP to the standard output.
func (s *ConsoleEmailService) SendSignupOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Signup Verification OTP", "to", to, "otp", otp)
	s.mu.Lock()
	s.lastOTPs[to+":signup"] = otp
	s.mu.Unlock()
	return nil
}

// SendPasswordResetOTP logs the Password Reset OTP to the standard output.
func (s *ConsoleEmailService) SendPasswordResetOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Password Reset OTP", "to", to, "otp", otp)
	s.mu.Lock()
	s.lastOTPs[to+":password_reset"] = otp
	s.mu.Unlock()
	return nil
}

// SendStudentVerificationOTP logs the Student Verification OTP to the standard output.
func (s *ConsoleEmailService) SendStudentVerificationOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Student Status Verification OTP", "to", to, "otp", otp)
	s.mu.Lock()
	s.lastOTPs[to+":student_verification"] = otp
	s.mu.Unlock()
	return nil
}

// SendEmailChangeOTP logs the Email Change OTP to the standard output.
func (s *ConsoleEmailService) SendEmailChangeOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Email Change Verification OTP", "to", to, "otp", otp)
	s.mu.Lock()
	s.lastOTPs[to+":email_change"] = otp
	s.mu.Unlock()
	return nil
}

// SendAdminUserCreatedEmail logs the admin user creation password to standard output.
func (s *ConsoleEmailService) SendAdminUserCreatedEmail(to string, password string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Admin User Created Email", "to", to, "password", password)
	s.mu.Lock()
	s.lastOTPs[to+":admin_created"] = password
	s.mu.Unlock()
	return nil
}
