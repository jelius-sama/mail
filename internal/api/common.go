package api

import (
    "encoding/json"
    "net/http"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "github.com/jelius-sama/logger"
)

func Error(w http.ResponseWriter, err config.ErrorResponse) {
    if w == nil && err.Error != nil {
        logger.Error(err.Error.Error())
        return
    }

    if err.Error != nil {
        logger.Error(err.Error.Error())
    }

    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(err.Code)
    json.NewEncoder(w).Encode(err)
}

