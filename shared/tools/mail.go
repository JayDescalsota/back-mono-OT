package tools

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/gomail.v2"

	"github.com/clinicmanager/shared/setting"
)

func SendEmail(to, subject, body string) error {

	env, errorEnv := setting.LoadAndValidateEnv([]string{
		"SMTP_FROM",
		"SMTP_PASSWORD",
		"SMTP_HOST",
		"SMTP_PORT",
	})

	if len(errorEnv) > 0 {
		return fmt.Errorf("failed to load mail env settings, missing keys: %v", errorEnv)
	}

	from := env["SMTP_FROM"]
	password := env["SMTP_PASSWORD"]
	host := env["SMTP_HOST"]
	portStr := env["SMTP_PORT"]
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return fmt.Errorf("failed to convert port to int: %w", err)
	}

	// Most SMTP servers authenticate with the From address itself, but some
	// (e.g. Brevo) want the ACCOUNT email as the username while the visible
	// From stays the verified sender. SMTP_USER (or legacy SMTP_USERNAME)
	// overrides when set.
	username := firstNonEmpty(os.Getenv("SMTP_USER"), os.Getenv("SMTP_USERNAME"))
	if username == "" {
		username = from
	}

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)

	d := gomail.NewDialer(host, port, username, password)

	if err := d.DialAndSend(m); err != nil {
		return err
	}

	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
