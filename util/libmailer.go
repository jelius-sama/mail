package util

import (
    "fmt"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    libmailer "github.com/jelius-sama/libmailer/api"
)

func SendMail(m model.Mail, attachments map[int][]byte) ([]byte, error) {
    var rawEmailBytes = []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s", m.From.NamedAddress, m.To.NamedAddress, m.Subject, m.Body.HTML))

    // TODO: Save attachments to fs
    if err := libmailer.SendMail(
        config.AppConfig.SMTP.Endpoint,
        config.AppConfig.SMTP.Port,
        config.AppConfig.SMTP.Username,
        config.AppConfig.SMTP.Password,
        m.From.NamedAddress,
        m.To.NamedAddress,
        m.Subject,
        m.Body.HTML,
        m.CC,
        m.BCC,
        nil,
    ); err != nil {
        return nil, err
    }

    return rawEmailBytes, nil
}

