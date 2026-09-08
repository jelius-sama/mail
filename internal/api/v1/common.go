package v1

import (
    "net/http"
    "strconv"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
)

func formatIMAPDialAddress() string {
    return config.AppConfig.IMAP.Endpoint + ":" + strconv.Itoa(config.AppConfig.IMAP.Port)
}

func imapConErr(w http.ResponseWriter, err ...error) {
    if len(err) == 0 {
        err = append(err, nil)
    }

    api.Error(w, config.ErrorResponse{
        Code:    http.StatusInternalServerError,
        Message: "IMAP connection failed",
        Error:   err[0],
    })
}

func imapAuthErr(w http.ResponseWriter, err ...error) {
    if len(err) == 0 {
        err = append(err, nil)
    }

    api.Error(w, config.ErrorResponse{
        Code:    http.StatusInternalServerError,
        Message: "IMAP authentication failed",
        Error:   err[0],
    })
}

func inexistentAccount(w http.ResponseWriter, err ...error) {
    if len(err) == 0 {
        err = append(err, nil)
    }

    api.Error(w, config.ErrorResponse{
        Code:    http.StatusBadRequest,
        Message: "Account does not exists",
        Error:   err[0],
    })
}

