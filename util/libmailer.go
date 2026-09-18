package util

import (
    "fmt"
    "net/mail"
    "os"
    "strings"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    "gopkg.in/gomail.v2"
)

// Helper to format a slice of MailUser into a comma-separated string
func formatAddressList(users []model.MailUser) string {
    if len(users) == 0 {
        return ""
    }
    var addrs []string
    for _, u := range users {
        if len(u.NamedAddress) != 0 {
            addrs = append(addrs, u.NamedAddress)
        } else {
            addrs = append(addrs, u.Address)
        }
    }
    return strings.Join(addrs, ", ")
}

func BuildEMail(m *model.Mail, attachments map[int][]byte) *strings.Builder {
    var builder strings.Builder

    // Build standard MIME headers
    fmt.Fprintf(&builder, "From: %s\r\n", m.From.NamedAddress)

    if len(m.To) > 0 {
        fmt.Fprintf(&builder, "To: %s\r\n", formatAddressList(m.To))
    }
    if len(m.CC) > 0 {
        fmt.Fprintf(&builder, "Cc: %s\r\n", formatAddressList(m.CC))
    }
    // RFC 5322 Section 3.6.3: omit BCC from the raw string so it stays hidden from recipients,

    fmt.Fprintf(&builder, "Subject: %s\r\n", m.Subject)
    fmt.Fprintf(&builder, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
    builder.WriteString("MIME-Version: 1.0\r\n")

    // Set Content-Type based on payload
    var bodyStr = m.Body.Text
    var contentType = "text/plain; charset=\"UTF-8\""

    if len(m.Body.HTML) > 0 {
        bodyStr = m.Body.HTML
        contentType = "text/html; charset=\"UTF-8\""
    }

    // The extra \r\n after Content-Type creates the blank line separating headers from the body
    fmt.Fprintf(&builder, "Content-Type: %s\r\n\r\n", contentType)

    // Append the actual message body
    builder.WriteString(bodyStr)

    return &builder
}

func SendMail(m model.Mail, attachments map[int][]byte) ([]byte, error) {
    // TODO: Handle attachment later (need to be saved to fs, etc.)
    if err := sendMail(
        config.AppConfig.SMTP.Endpoint,
        config.AppConfig.SMTP.Port,
        config.AppConfig.SMTP.Username,
        config.AppConfig.SMTP.Password,
        m.From.NamedAddress,
        m.Subject,
        IfElse(len(m.Body.HTML) == 0, m.Body.Text, m.Body.HTML),
        m.To,
        m.CC,
        m.BCC,
        nil,
    ); err != nil {
        return nil, err
    }

    return []byte(BuildEMail(&m, attachments).String()), nil
}

// formatEmailAddress handles email formats like "Name <email@domain.com>" or "email@domain.com"
func formatEmailAddress(addr string) string {
    parsed, err := mail.ParseAddress(addr)
    if err != nil {
        return addr
    }
    return parsed.String()
}

// sendMail sends an email using provided parameters
func sendMail(smtpHost string, smtpPort int, username, password, from, subject, body string, to, cc, bcc []model.MailUser, attachments []string) error {
    m := gomail.NewMessage()

    // Set From with proper formatting
    m.SetHeader("From", formatEmailAddress(from))

    // Set To with proper formatting
    if len(to) > 0 {
        formattedTo := make([]string, len(to))
        for i, addr := range to {
            formattedTo[i] = formatEmailAddress(addr.NamedAddress)
        }
        m.SetHeader("To", formattedTo...)
    }

    // Set CC if provided
    if len(cc) > 0 {
        formattedCC := make([]string, len(cc))
        for i, addr := range cc {
            formattedCC[i] = formatEmailAddress(addr.NamedAddress)
        }
        m.SetHeader("Cc", formattedCC...)
    }

    // Set BCC if provided
    if len(bcc) > 0 {
        formattedBCC := make([]string, len(bcc))
        for i, addr := range bcc {
            formattedBCC[i] = formatEmailAddress(addr.NamedAddress)
        }
        m.SetHeader("Bcc", formattedBCC...)
    }

    m.SetHeader("Subject", subject)

    // Detect content type (simple check for HTML)
    if strings.Contains(body, "<html") || strings.Contains(body, "<HTML") {
        m.SetBody("text/html", body)
    } else {
        m.SetBody("text/plain", body)
    }

    // Add attachments
    for _, attachment := range attachments {
        if _, err := os.Stat(attachment); err != nil {
            return fmt.Errorf("attachment not found: %s", attachment)
        }
        m.Attach(attachment)
    }

    d := gomail.NewDialer(smtpHost, smtpPort, username, password)
    return d.DialAndSend(m)
}

