package v1

import (
    "bytes"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "strconv"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "github.com/emersion/go-imap/v2"
    "github.com/emersion/go-imap/v2/imapclient"
    "github.com/emersion/go-message/mail"
)

type MessageDetail struct {
    UID     uint32 `json:"uid"`
    Subject string `json:"subject"`
    From    string `json:"from"`
    Date    string `json:"date"`
    Unread  bool   `json:"unread"`
    Body    struct {
        Text *string `json:"text,omitempty"`
        HTML *string `json:"html,omitempty"`
    } `json:"body"`
}

func ReadMessage(w http.ResponseWriter, r *http.Request) {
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
        return
    }

    // Fetch the FULL body by UID
    // Passing an imap.UIDSetNum automatically triggers a UID FETCH
    var uidSet = imap.UIDSetNum(imap.UID(uid))

    // Create a specifier for the entire raw message
    var bodySection = &imap.FetchItemBodySection{}
    var fetchOptions = &imap.FetchOptions{
        Envelope:    true,
        Flags:       true,
        BodySection: []*imap.FetchItemBodySection{bodySection},
    }

    var msgs, fetchErr = client.Fetch(uidSet, fetchOptions).Collect()
    if fetchErr != nil || len(msgs) == 0 {
        http.Error(w, "Message not found", http.StatusNotFound)
        return
    }

    var msg = msgs[0]

    // Extract the raw bytes of the email body
    var bodyBytes = msg.FindBodySection(bodySection)
    // Could it be an empty email and a valid state?
    if bodyBytes == nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to extract message body",
            Error:   nil,
        })
        return
    }

    // Parse the MIME structure using go-message via a bytes.Reader
    var mr, readErr = mail.CreateReader(bytes.NewReader(bodyBytes))
    if readErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to parse email",
            Error:   readErr,
        })
        return
    }

    var isUnread = true
    for _, flag := range msg.Flags {
        if flag == imap.FlagSeen { // \Seen flag
            isUnread = false
            break
        }
    }

    var fromName string
    if msg.Envelope != nil && len(msg.Envelope.From) > 0 {
        var from = msg.Envelope.From[0]
        fromName = fmt.Sprintf("%s <%s@%s>", from.Name, from.Mailbox, from.Host)
    }

    var detail MessageDetail = MessageDetail{
        UID:     uint32(uid),
        Subject: msg.Envelope.Subject,
        From:    fromName,
        Date:    msg.Envelope.Date.UTC().Format(time.RFC3339),
        Unread:  isUnread,
    }

    // Iterate through MIME parts to extract Text and HTML
    for {
        var p, err = mr.NextPart()
        if err == io.EOF {
            break
        }

        switch h := p.Header.(type) {
        case *mail.InlineHeader:
            var contentType, _, _ = h.ContentType()
            var b, _ = io.ReadAll(p.Body)
            var body = string(b)

            switch contentType {
            case "text/plain":
                detail.Body.Text = &body
            case "text/html":
                detail.Body.HTML = &body
            }
        }
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(detail)
}

