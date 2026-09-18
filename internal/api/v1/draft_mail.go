package v1

import (
    "encoding/json"
    "net/http"
    "net/mail"
    "strconv"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    "git.jelius.dev/jelius-sama/mail/util"
    "github.com/emersion/go-imap/v2"
    "github.com/emersion/go-imap/v2/imapclient"
)

func DraftMessage(w http.ResponseWriter, r *http.Request) {
    var accID, err = strconv.Atoi(r.PathValue("account_id"))
    if err != nil {
        inexistentAccount(w)
        return
    }

    var account, exists = config.AppConfig.Account[accID]
    if !exists {
        inexistentAccount(w)
        return
    }

    // TODO: Support attachments
    // Decode the JSON Request Body
    var req ComposeRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid request payload",
            Error:   nil,
        })
        return
    }

    // Parse and Validate the 'From' Field
    var parsedFrom, parseErr = mail.ParseAddress(req.From)
    if parseErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid sender address format",
            Error:   nil,
        })
        return
    }

    if parsedFrom.Address != account.User.Address {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusForbidden,
            Message: "Sender address does not match the authenticated account",
            Error:   nil,
        })
        return
    }

    // Parse To, CC, and BCC lists
    var toUsers, parseToErr = parseAddressList(req.To)
    if parseToErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid 'To' address format",
            Error:   nil,
        })
        return
    }

    var ccUsers, parseCcErr = parseAddressList(req.Cc)
    if parseCcErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid 'CC' address format",
            Error:   nil,
        })
        return
    }

    var bccUsers, parseBccErr = parseAddressList(req.Bcc)
    if parseBccErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Invalid 'BCC' address format",
            Error:   nil,
        })
        return
    }

    var mailPayload = model.Mail{
        From: model.MailUser{
            Address:      parsedFrom.Address,
            Name:         parsedFrom.Name,
            NamedAddress: parsedFrom.String(),
        },
        To:      toUsers,
        CC:      ccUsers,
        BCC:     bccUsers,
        Subject: req.Subject,
        Body: model.Body{
            Text: req.Body,
        },
        Attachment: nil,
    }

    // Send the email
    var rawEmailBytes = []byte(util.BuildEMail(&mailPayload, nil).String())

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

    var options = &imap.AppendOptions{
        Flags: []imap.Flag{imap.FlagDraft},
        Time:  time.Now(),
    }

    var appendCmd = client.Append("Drafts", int64(len(rawEmailBytes)), options)

    if _, err := appendCmd.Write(rawEmailBytes); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to write to Drafts folder",
            Error:   err,
        })
        return
    }

    if err := appendCmd.Close(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to close append stream",
            Error:   err,
        })
        return
    }

    if _, err := appendCmd.Wait(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "IMAP server rejected the append",
            Error:   err,
        })
        return
    }

    w.WriteHeader(http.StatusOK)
}

