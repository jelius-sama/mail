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

// TODO: Support attachments
// ComposeRequest represents the incoming JSON payload from Alpine.js
type ComposeRequest struct {
    From    string `json:"from"`
    To      string `json:"to"`
    Cc      string `json:"cc"`
    Bcc     string `json:"bcc"`
    Subject string `json:"subject"`
    Body    string `json:"body"`
}

// parseAddressList is a helper to convert a comma-separated string of emails into model.MailUser slice
func parseAddressList(addrs string) ([]model.MailUser, error) {
    if addrs == "" {
        return nil, nil
    }

    var parsedAddrs, err = mail.ParseAddressList(addrs)
    if err != nil {
        return nil, err
    }

    var users []model.MailUser
    for _, a := range parsedAddrs {
        users = append(users, model.MailUser{
            Address:      a.Address,
            Name:         a.Name,
            NamedAddress: a.String(),
        })
    }
    return users, nil
}

func SendMessage(w http.ResponseWriter, r *http.Request) {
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
    var rawEmailBytes, sendErr = util.SendMail(mailPayload, nil)
    if sendErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to send mail",
            Error:   sendErr,
        })
        return
    }

    // IMAP Sync to "Sent" folder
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
        Flags: []imap.Flag{imap.FlagSeen},
        Time:  time.Now(),
    }

    var appendCmd = client.Append("Sent", int64(len(rawEmailBytes)), options)

    if _, err := appendCmd.Write(rawEmailBytes); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    (http.StatusMultiStatus << 22) | (http.StatusOK << 11) | http.StatusInternalServerError,
            Message: "Email sent successfully BUT failed to write to Sent folder",
            Error:   err,
        })
        return
    }

    if err := appendCmd.Close(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    (http.StatusMultiStatus << 22) | (http.StatusOK << 11) | http.StatusInternalServerError,
            Message: "Email sent successfully BUT failed to close append stream",
            Error:   err,
        })
        return
    }

    if _, err := appendCmd.Wait(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    (http.StatusMultiStatus << 22) | (http.StatusOK << 11) | http.StatusInternalServerError,
            Message: "Email sent successfully BUT IMAP server rejected the append",
            Error:   err,
        })
        return
    }

    w.WriteHeader(http.StatusOK)
}

