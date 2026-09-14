package v1

import (
    "encoding/json"
    "net/http"
    "strconv"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "github.com/emersion/go-imap/v2"
    "github.com/emersion/go-imap/v2/imapclient"
)

type MoveReq struct {
    Destination string `json:"destination"`
}

func MoveMessage(w http.ResponseWriter, r *http.Request) {
    var mailbox = r.PathValue("mailbox")
    var uidStr = r.PathValue("uid")
    var uid, parseErr = strconv.ParseUint(uidStr, 10, 32)
    if parseErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid argument provided for `uid`",
            Error:   nil,
        })
        return
    }

    var req MoveReq
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid body payload",
            Error:   nil,
        })
        return
    }

    var accID, err = strconv.Atoi(r.PathValue("account_id"))
    if err != nil {
        inexistentAccount(w)
        return
    }

    account, exists := config.AppConfig.Account[accID]
    if !exists {
        inexistentAccount(w)
        return
    }

    var client, dialErr = imapclient.DialTLS(formatIMAPDialAddress(), nil)
    if dialErr != nil {
        imapConErr(w, dialErr)
        return
    }
    defer client.Close()

    if err := client.Login(account.User.Address, account.Password).Wait(); err != nil {
        imapAuthErr(w, err)
        return
    }

    if _, err := client.Select(mailbox, nil).Wait(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to select mailbox",
            Error:   err,
        })
    }

    var uidSet = imap.UIDSetNum(imap.UID(uid))

    // Execute the MOVE command
    if _, err := client.Move(uidSet, req.Destination).Wait(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to move message",
            Error:   err,
        })
        return
    }

    w.WriteHeader(http.StatusOK)
}

