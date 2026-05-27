package services

import (
	"log/slog"
)

// EmailService defines the interface for sending emails.
type EmailService interface {
	SendSignupOTP(to string, otp string) error
	SendPasswordResetOTP(to string, otp string) error
	SendStudentVerificationOTP(to string, otp string) error
	SendEmailChangeOTP(to string, otp string) error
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

// ConsoleEmailService is an EmailService implementation that logs emails to standard output.
type ConsoleEmailService struct{}

// NewConsoleEmailService creates a new ConsoleEmailService.
func NewConsoleEmailService() *ConsoleEmailService {
	return &ConsoleEmailService{}
}

// SendSignupOTP logs the Signup OTP to the standard output.
func (s *ConsoleEmailService) SendSignupOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Signup Verification OTP", "to", to, "otp", otp)
	return nil
}

// SendPasswordResetOTP logs the Password Reset OTP to the standard output.
func (s *ConsoleEmailService) SendPasswordResetOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Password Reset OTP", "to", to, "otp", otp)
	return nil
}

// SendStudentVerificationOTP logs the Student Verification OTP to the standard output.
func (s *ConsoleEmailService) SendStudentVerificationOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Student Status Verification OTP", "to", to, "otp", otp)
	return nil
}

// SendEmailChangeOTP logs the Email Change OTP to the standard output.
func (s *ConsoleEmailService) SendEmailChangeOTP(to string, otp string) error {
	slog.Info("📧 [EMAIL MOCK] Sending Email Change Verification OTP", "to", to, "otp", otp)
	return nil
}
