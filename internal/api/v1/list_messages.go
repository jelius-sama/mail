package v1

import (
    "encoding/json"
    "fmt"
    "net/http"
    "strconv"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "github.com/emersion/go-imap/v2"
    "github.com/emersion/go-imap/v2/imapclient"
)

type MessageSummary struct {
    UID     uint32 `json:"uid"`
    Subject string `json:"subject"`
    From    string `json:"from"`
    Date    string `json:"date"`
    Unread  bool   `json:"unread"`
}

func ListMessages(w http.ResponseWriter, r *http.Request) {
    var limit uint32
    if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err != nil || l == 0 {
        limit = 25
    } else {
        limit = uint32(l)
    }

    var skip uint32
    if s := r.URL.Query().Get("skip"); len(s) != 0 {
        if sk, err := strconv.Atoi(s); err != nil {
            api.Error(w, config.ErrorResponse{
                Code:    http.StatusBadRequest,
                Message: "Invalid argument provided for `skip`",
                Error:   nil,
            })
            return
        } else {
            skip = uint32(sk)
        }
    }

    var mailbox = r.PathValue("mailbox")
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

    var selectData, selectErr = client.Select(mailbox, nil).Wait()
    if selectErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusNotFound,
            Message: "Mailbox not found",
            Error:   selectErr,
        })
        return
    }

    var totalMessages = selectData.NumMessages
    if totalMessages == 0 {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode([]MessageSummary{})
        return
    }

    // If we skip more messages than exist, return empty
    if skip >= totalMessages {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode([]MessageSummary{})
        return
    }

    // The end of our window is the newest message minus the skipped amount
    var end = totalMessages - skip

    // The start of our window is the end minus limit (bounded to 1 so it doesn't underflow)
    var start uint32 = 1
    if end > uint32(limit) {
        start = end - uint32(limit) + 1
    }

    var seqSet imap.SeqSet
    seqSet.AddRange(start, end)

    // Fetch Envelope, UID, and Flags
    var fetchOptions = &imap.FetchOptions{
        Envelope: true,
        Flags:    true,
        UID:      true,
    }

    // Use Collect() to easily gather all messages into a slice of buffers
    var msgs, fetchErr = client.Fetch(seqSet, fetchOptions).Collect()
    if fetchErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to fetch messages",
            Error:   fetchErr,
        })
        return
    }

    var messages []MessageSummary
    for _, msg := range msgs {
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

        messages = append(messages, MessageSummary{
            UID:     uint32(msg.UID), // Extract UID
            Subject: msg.Envelope.Subject,
            From:    fromName,
            Date:    msg.Envelope.Date.UTC().Format(time.RFC3339),
            Unread:  isUnread,
        })
    }

    // Reverse the slice so the newest emails appear first for the frontend
    for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
        messages[i], messages[j] = messages[j], messages[i]
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(messages)
}

