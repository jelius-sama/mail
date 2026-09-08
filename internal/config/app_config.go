package config

import (
    "errors"
    "math"
    "net/mail"
    "strconv"

    "gopkg.in/ini.v1"
)

type AppConfigT struct {
    IMAP    imap
    SMTP    smtp
    Account map[string]Account
}

var AppConfig AppConfigT

type imap struct {
    Endpoint string
    Port     int
}

type smtp struct {
    Endpoint string
    Port     int
    Username string
    Password string
}

type Account struct {
    Email        string
    NamedAddress string
    Password     string
}

func InitAppConfig(iniPath string) error {
    var cfg, err = ini.Load(iniPath)
    if err != nil {
        return err
    }

    if endpoint := cfg.Section("imap").Key("endpoint").String(); len(endpoint) != 0 {
        AppConfig.IMAP.Endpoint = endpoint
    } else {
        return errors.New("imap `endpoint` not configured")
    }

    if port, err := cfg.Section("imap").Key("port").Int(); err == nil {
        AppConfig.IMAP.Port = port
    } else {
        return err
    }

    if endpoint := cfg.Section("smtp").Key("endpoint").String(); len(endpoint) != 0 {
        AppConfig.SMTP.Endpoint = endpoint
    } else {
        return errors.New("smtp `endpoint` not configured")
    }

    if port, err := cfg.Section("smtp").Key("port").Int(); err == nil {
        AppConfig.SMTP.Port = port
    } else {
        return err
    }

    if username := cfg.Section("smtp").Key("username").String(); len(username) != 0 {
        AppConfig.SMTP.Username = username
    } else {
        return errors.New("smtp `username` not configured")
    }

    if password := cfg.Section("smtp").Key("password").String(); len(password) != 0 {
        AppConfig.SMTP.Password = password
    } else {
        return errors.New("smtp `password` not configured")
    }

    AppConfig.Account = make(map[string]Account)
    for i := range math.MaxInt {
        if !cfg.HasSection(strconv.Itoa(i)) {
            break
        }

        var acc Account
        if email := cfg.Section(strconv.Itoa(i)).Key("email").String(); len(email) != 0 {
            var parsed, err = mail.ParseAddress(email)
            if err != nil {
                return err
            }
            acc.Email = parsed.Address
            acc.NamedAddress = email
        } else {
            return errors.New("account index " + strconv.Itoa(i) + " `email` not configured")
        }

        if password := cfg.Section(strconv.Itoa(i)).Key("password").String(); len(password) != 0 {
            acc.Password = password
        } else {
            return errors.New("account index " + strconv.Itoa(i) + " `password` not configured")

        }

        AppConfig.Account[strconv.Itoa(i)] = acc
    }

    return nil
}

