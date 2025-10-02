// Package email handles email sending
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"net/smtp"
	"strings"

	"github.com/a-h/templ"
	"github.com/kamalsingh2000238/gobase/internal/cfg"
)

type EmailService struct {
	smtpHost     string
	smtpPort     string
	defaultFrom  string
	smtpUsername string
	smtpPassword string
	useTLS       bool
}

func NewService(cfg cfg.SMTPConfig) *EmailService {
	return &EmailService{
		smtpHost:     cfg.Host,
		smtpPort:     cfg.Port,
		defaultFrom:  cfg.FromAddress,
		smtpUsername: cfg.Username,
		smtpPassword: cfg.Password,
		useTLS:       cfg.UseTLS,
	}
}

func (s *EmailService) sendEmail(from string, to, cc, bcc []string, subject string, template templ.Component) error {
	var emailBody bytes.Buffer
	if err := template.Render(context.Background(), &emailBody); err != nil {
		return fmt.Errorf("failed to render email template: %w", err)
	}

	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("From: %s\r\n", from))
	msg.WriteString(fmt.Sprintf("To: %s\r\n", strings.Join(to, ", ")))
	msg.WriteString(fmt.Sprintf("CC: %s\r\n", strings.Join(cc, ", ")))
	msg.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
	msg.WriteString("\r\n") // heading and body are separated by a line
	msg.WriteString(emailBody.String())

	addr := fmt.Sprintf("%s:%s", s.smtpHost, s.smtpPort)

	var allRecipients []string
	allRecipients = append(allRecipients, to...)
	allRecipients = append(allRecipients, cc...)
	allRecipients = append(allRecipients, bcc...)

	if !s.useTLS {
		return s.sendEmailWithoutTLS(addr, from, allRecipients, msg.String())
	}

	return s.sendEmailWithTLS(addr, from, allRecipients, msg.String())
}

func (s *EmailService) sendEmailWithoutTLS(addr, from string, allRecipients []string, msg string) error {
	var auth smtp.Auth

	err := smtp.SendMail(addr, auth, from, allRecipients, []byte(msg))
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	return nil
}

func (s *EmailService) sendEmailWithTLS(addr, from string, allRecipients []string, msg string) error {
	if s.smtpUsername == "" || s.smtpPassword == "" {
		return fmt.Errorf("smpt username or password not present")
	}

	auth := smtp.PlainAuth("", s.smtpUsername, s.smtpPassword, s.smtpHost)

	tlsConfig := &tls.Config{
		InsecureSkipVerify: false,
		ServerName:         s.smtpHost,
	}

	conn, err := tls.Dial("tcp", addr, tlsConfig)
	if err != nil {
		return fmt.Errorf("failed to connect with TLS: %w", err)
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, s.smtpHost)
	if err != nil {
		return fmt.Errorf("failed to create SMTP client: %w", err)
	}
	defer client.Quit()

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("authentication failed: %w", err)
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}

	for _, recipient := range allRecipients {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("failed to set recipient %s: %w", recipient, err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to get data writer: %w", err)
	}
	defer writer.Close()

	_, err = writer.Write([]byte(msg))
	if err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	return nil
}
