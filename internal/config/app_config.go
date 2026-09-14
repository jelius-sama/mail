package config

import (
    "encoding/hex"
    "errors"
    "math"
    "net/mail"
    "strconv"

    "git.jelius.dev/jelius-sama/mail/internal/model"
    "gopkg.in/ini.v1"
)

type AppConfigT struct {
    Server  server
    IMAP    imap
    SMTP    smtp
    Account map[int]Account
}

var AppConfig AppConfigT

type server struct {
    Version       int64
    JWTToken      []byte
    AdminEmail    string
    NoReply       model.MailUser
    AdminPassword []byte
}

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
    User     model.MailUser
    Password string
}

func InitAppConfig(iniPath string) error {
    var cfg, err = ini.Load(iniPath)
    if err != nil {
        return err
    }

    if versionStr := cfg.Section("server").Key("version").String(); len(versionStr) != 0 {
        // Base 0 allows parsing of "0x..." hex strings automatically
        if version, err := strconv.ParseInt(versionStr, 0, 64); err == nil {
            AppConfig.Server.Version = version
        } else {
            return errors.New("server `version` is invalid")
        }
    } else {
        return errors.New("server `version` not configured")
    }

    if token := cfg.Section("server").Key("jwt_token").String(); len(token) != 0 {
        AppConfig.Server.JWTToken, err = hex.DecodeString(token)
        if err != nil {
            return err // Invalid hex string
        }
    } else {
        return errors.New("server `jwt_token` not configured")
    }

    if adminEmail := cfg.Section("server").Key("admin_email").String(); len(adminEmail) != 0 {
        AppConfig.Server.AdminEmail = adminEmail
    } else {
        return errors.New("server `admin_email` not configured")
    }

    if noreply := cfg.Section("server").Key("noreply").String(); len(noreply) != 0 {
        var user model.MailUser
        var parsed, err = mail.ParseAddress(noreply)
        if err != nil {
            return err
        }
        user.Address = parsed.Address
        user.NamedAddress = noreply
        user.Name = parsed.Name

        AppConfig.Server.NoReply = user
    } else {
        return errors.New("server `admin_email` not configured")
    }

    if adminPass := cfg.Section("server").Key("admin_password").String(); len(adminPass) != 0 {
        AppConfig.Server.AdminPassword, err = hex.DecodeString(adminPass)
        if err != nil {
            return err // Invalid hex string
        }
    } else {
        return errors.New("server `admin_password` not configured")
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

    AppConfig.Account = make(map[int]Account)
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
            acc.User.Address = parsed.Address
            acc.User.NamedAddress = email
            acc.User.Name = parsed.Name
        } else {
            return errors.New("account index " + strconv.Itoa(i) + " `email` not configured")
        }

        if password := cfg.Section(strconv.Itoa(i)).Key("password").String(); len(password) != 0 {
            acc.Password = password
        } else {
            return errors.New("account index " + strconv.Itoa(i) + " `password` not configured")

        }

        AppConfig.Account[i] = acc
    }

    return nil
}

