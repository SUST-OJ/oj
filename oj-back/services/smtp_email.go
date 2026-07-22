package services

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
)

// SMTPEmailService is an EmailService implementation that sends emails using SMTP.
type SMTPEmailService struct {
	host     string
	port     int
	username string
	password string
	sender   string
	// DialContext allows injecting a custom dialer for unit testing.
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
}

// NewSMTPEmailService creates a new SMTPEmailService.
func NewSMTPEmailService(host string, port int, username, password, sender string) *SMTPEmailService {
	return &SMTPEmailService{
		host:     host,
		port:     port,
		username: username,
		password: password,
		sender:   sender,
	}
}

// sendEmail sends an HTML email via SMTP.
func (s *SMTPEmailService) sendEmail(to, subject, htmlBody string) error {
	addr := fmt.Sprintf("%s:%d", s.host, s.port)

	var conn net.Conn
	var err error

	tlsConfig := &tls.Config{
		ServerName: s.host,
	}
	// Bypass verification on localhost for local development / testing
	if s.host == "127.0.0.1" || s.host == "localhost" {
		tlsConfig.InsecureSkipVerify = true
	}

	// Establish connection (Implicit TLS vs Explicit STARTTLS)
	// Port 465 is the standard SMTPS port requiring implicit TLS immediately.
	if s.port == 465 {
		if s.DialContext != nil {
			rawConn, err := s.DialContext(context.Background(), "tcp", addr)
			if err == nil {
				conn = tls.Client(rawConn, tlsConfig)
			}
		} else {
			conn, err = tls.Dial("tcp", addr, tlsConfig)
		}
		if err != nil {
			slog.Error("failed to dial SMTP over SSL (port 465)", "to", to, "subject", subject, "error", err)
			return fmt.Errorf("failed to dial SMTP over SSL (port 465): %w", err)
		}
	} else {
		if s.DialContext != nil {
			conn, err = s.DialContext(context.Background(), "tcp", addr)
		} else {
			conn, err = net.Dial("tcp", addr)
		}
		if err != nil {
			slog.Error("failed to dial SMTP (plain)", "to", to, "subject", subject, "error", err)
			return fmt.Errorf("failed to dial SMTP (plain): %w", err)
		}
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		slog.Error("failed to create SMTP client", "to", to, "subject", subject, "error", err)
		return fmt.Errorf("failed to create SMTP client: %w", err)
	}
	defer client.Close()

	// Upgrade connection via STARTTLS if supported and not already on SSL/TLS
	if s.port != 465 {
		if hasStartTLS, _ := client.Extension("STARTTLS"); hasStartTLS {
			if err = client.StartTLS(tlsConfig); err != nil {
				slog.Error("failed to start TLS upgrade via STARTTLS", "to", to, "subject", subject, "error", err)
				return fmt.Errorf("failed to start TLS: %w", err)
			}
		} else {
			// PlainAuth refuses to send credentials over an unencrypted connection to non-localhost servers.
			// Return a clear, non-silent failure error if remote SMTP does not support STARTTLS.
			if s.username != "" && s.host != "localhost" && s.host != "127.0.0.1" {
				err = fmt.Errorf("smtp server %s does not advertise STARTTLS; PlainAuth refuses to send credentials over unencrypted connection to remote hosts", s.host)
				slog.Error("PlainAuth credential safety refusal", "to", to, "subject", subject, "error", err)
				return err
			}
		}
	}

	// Authenticate if credentials are provided
	if s.username != "" && s.password != "" {
		auth := smtp.PlainAuth("", s.username, s.password, s.host)
		if err = client.Auth(auth); err != nil {
			slog.Error("SMTP authentication failed", "to", to, "subject", subject, "error", err)
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}

	// Set the sender and recipient
	if err = client.Mail(s.sender); err != nil {
		slog.Error("SMTP MAIL command failed", "to", to, "subject", subject, "error", err)
		return fmt.Errorf("SMTP MAIL command failed: %w", err)
	}
	if err = client.Rcpt(to); err != nil {
		slog.Error("SMTP RCPT command failed", "to", to, "subject", subject, "error", err)
		return fmt.Errorf("SMTP RCPT command failed: %w", err)
	}

	// Write data stream
	w, err := client.Data()
	if err != nil {
		slog.Error("SMTP DATA command failed", "to", to, "subject", subject, "error", err)
		return fmt.Errorf("SMTP DATA command failed: %w", err)
	}

	// Prepare RFC-822 formatted headers with CRLF (\r\n) line endings
	header := make(map[string]string)
	header["From"] = s.sender
	header["To"] = to
	header["Subject"] = subject
	header["MIME-Version"] = "1.0"
	header["Content-Type"] = "text/html; charset=\"UTF-8\""

	message := ""
	for k, v := range header {
		message += fmt.Sprintf("%s: %s\r\n", k, v)
	}
	message += "\r\n" + htmlBody

	_, err = w.Write([]byte(message))
	if err != nil {
		w.Close()
		slog.Error("failed to write SMTP message data", "to", to, "subject", subject, "error", err)
		return fmt.Errorf("failed to write SMTP message data: %w", err)
	}

	err = w.Close()
	if err != nil {
		slog.Error("failed to close SMTP DATA writer", "to", to, "subject", subject, "error", err)
		return fmt.Errorf("failed to close SMTP DATA writer: %w", err)
	}

	_ = client.Quit() // Close SMTP session cleanly

	slog.Info("📧 SMTP Email sent successfully", "to", to, "subject", subject)
	return nil
}

// SendSignupOTP sends the signup verification code.
func (s *SMTPEmailService) SendSignupOTP(to string, otp string) error {
	title := "Verify Your Email"
	subtitle := "Welcome to SUST Online Judge! Please use the following 6-digit one-time password (OTP) to complete your registration."
	instructionText := "Enter this code in your browser window to verify your personal email address and activate your account."

	htmlBody := buildBaseTemplate(title, subtitle, otp, instructionText)
	subject := "Verify your email for SUST OJ"

	return s.sendEmail(to, subject, htmlBody)
}

// SendPasswordResetOTP sends the password reset code.
func (s *SMTPEmailService) SendPasswordResetOTP(to string, otp string) error {
	title := "Reset Your Password"
	subtitle := "We received a request to reset the password for your SUST Online Judge account. Use the verification code below to authorize this change."
	instructionText := "Once verified, you will be prompted to choose a new password. If you did not request a password reset, please ensure your account credentials are secure."

	htmlBody := buildBaseTemplate(title, subtitle, otp, instructionText)
	subject := "Reset your SUST OJ password"

	return s.sendEmail(to, subject, htmlBody)
}

// SendStudentVerificationOTP sends the student email linking code.
func (s *SMTPEmailService) SendStudentVerificationOTP(to string, otp string) error {
	title := "Verify Student Status"
	subtitle := "You have requested to verify your academic status at SUST by linking your official student email address."
	instructionText := "Enter the verification code below in your account settings to link your <code>@student.sust.edu</code> email. This will verify your student membership on the platform."

	htmlBody := buildBaseTemplate(title, subtitle, otp, instructionText)
	subject := "Verify your student status at SUST OJ"

	return s.sendEmail(to, subject, htmlBody)
}

// SendEmailChangeOTP sends the email-address change verification code.
func (s *SMTPEmailService) SendEmailChangeOTP(to string, otp string) error {
	title := "Confirm Email Change"
	subtitle := "We received a request to change the primary email address on your SUST Online Judge account to this address."
	instructionText := "Enter the verification code below to confirm this change. Once confirmed, you will need to use this new address to sign in."

	htmlBody := buildBaseTemplate(title, subtitle, otp, instructionText)
	subject := "Confirm your new email address at SUST OJ"

	return s.sendEmail(to, subject, htmlBody)
}

// SendAdminUserCreatedEmail sends an email with the auto-generated password to a user created by an admin.
func (s *SMTPEmailService) SendAdminUserCreatedEmail(to string, password string) error {
	title := "Account Created"
	subtitle := "An administrator has created an account for you on SUST Online Judge."
	instructionText := "Your temporary password is below. Please log in and change it immediately in your account settings."

	htmlBody := buildBaseTemplate(title, subtitle, password, instructionText)
	subject := "Your SUST OJ Account Has Been Created"

	return s.sendEmail(to, subject, htmlBody)
}

// buildBaseTemplate constructs a beautiful, responsive dark-themed HTML layout.
func buildBaseTemplate(title, subtitle, otp, instructionText string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>` + title + `</title>
  <style>
    body {
      margin: 0;
      padding: 0;
      background-color: #0A0A0C;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
      color: #E5E5EA;
      -webkit-font-smoothing: antialiased;
    }
    table {
      border-collapse: collapse;
    }
    .wrapper {
      width: 100%;
      background-color: #0A0A0C;
      padding: 40px 0;
    }
    .container {
      width: 100%;
      max-width: 600px;
      margin: 0 auto;
      background-color: #161618;
      border: 1px solid #2C2C2E;
      border-top: 4px solid #F07033;
      border-radius: 8px;
      overflow: hidden;
    }
    .header {
      padding: 32px 32px 20px 32px;
      border-bottom: 1px solid #2C2C2E;
    }
    .logo {
      font-size: 24px;
      font-weight: bold;
      color: #FFFFFF;
      text-decoration: none;
      letter-spacing: 1px;
    }
    .logo-orange {
      color: #F07033;
    }
    .logo-divider {
      color: #8E8E93;
      margin: 0 4px;
    }
    .content {
      padding: 32px;
    }
    .title {
      font-size: 22px;
      font-weight: 700;
      color: #FFFFFF;
      margin-top: 0;
      margin-bottom: 16px;
    }
    .text {
      font-size: 15px;
      line-height: 1.6;
      color: #D1D1D6;
      margin-bottom: 24px;
    }
    .otp-card {
      background-color: #242426;
      border: 1px solid #3A3A3C;
      border-radius: 6px;
      padding: 20px;
      text-align: center;
      margin: 28px 0;
    }
    .otp-code {
      font-size: 32px;
      font-weight: 800;
      color: #F07033;
      letter-spacing: 8px;
      font-family: Menlo, Monaco, "Courier New", Courier, monospace;
      margin: 0;
    }
    .warning-text {
      font-size: 13px;
      line-height: 1.5;
      color: #8E8E93;
      margin-bottom: 0;
      border-left: 2px solid #3A3A3C;
      padding-left: 12px;
    }
    .footer {
      background-color: #111112;
      padding: 24px 32px;
      border-top: 1px solid #2C2C2E;
      text-align: center;
    }
    .footer-text {
      font-size: 12px;
      color: #636366;
      line-height: 1.5;
      margin: 0;
    }
    .footer-heart {
      color: #F07033;
    }
  </style>
</head>
<body>
  <div class="wrapper">
    <table class="container" cellpadding="0" cellspacing="0" align="center">
      <!-- Header -->
      <tr>
        <td class="header">
          <div class="logo">
            <span class="logo-orange">SUST</span><span class="logo-divider">//</span><span class="logo-orange">OJ</span>
          </div>
        </td>
      </tr>
      <!-- Content -->
      <tr>
        <td class="content">
          <h1 class="title">` + title + `</h1>
          <p class="text">` + subtitle + `</p>
          
          <div class="otp-card">
            <h2 class="otp-code">` + otp + `</h2>
          </div>
          
          <p class="text">` + instructionText + `</p>
          
          <p class="warning-text">
            <strong>Security Notice:</strong> This code is valid for 15 minutes. Never share this code with anyone. If you did not request this email, you can safely ignore it.
          </p>
        </td>
      </tr>
      <!-- Footer -->
      <tr>
        <td class="footer">
          <p class="footer-text" style="margin-bottom: 8px; font-weight: 600; color: #8E8E93;">
            The SUST Online Judge
          </p>
          <p class="footer-text">
            Made with <span class="footer-heart">❤️</span> by the students of CSE, SUST
          </p>
        </td>
      </tr>
    </table>
  </div>
</body>
</html>`
}
