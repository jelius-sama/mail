package v1

import (
    "encoding/json"
    "fmt"
    "net/http"
    "strconv"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "github.com/emersion/go-imap/v2"
    "github.com/emersion/go-imap/v2/imapclient"
    "github.com/jelius-sama/logger"
)

// Mailbox represents the JSON payload sent to the frontend
type Mailbox struct {
    Name        string `json:"name"`
    UnreadCount uint32 `json:"unread_count"`
    TotalCount  uint32 `json:"total_count"`
}

func ListMailboxes(w http.ResponseWriter, r *http.Request) {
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

    var listCmd = client.List("", "*", nil)
    var listData, listErr = listCmd.Collect()
    if listErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to fetch folders",
            Error:   listErr,
        })
        return
    }

    var mailboxes []Mailbox

    for _, mbox := range listData {
        var statusCmd = client.Status(mbox.Mailbox, &imap.StatusOptions{
            NumMessages: true,
            NumUnseen:   true,
        })

        var statusData, err = statusCmd.Wait()
        if err != nil {
            logger.Warning(fmt.Sprintf("Failed to get status for %s: %v", mbox.Mailbox, err))
            continue
        }

        // Handle pointers safely
        var unseen, total uint32
        if statusData.NumUnseen != nil {
            unseen = *statusData.NumUnseen
        }
        if statusData.NumMessages != nil {
            total = *statusData.NumMessages
        }

        mailboxes = append(mailboxes, Mailbox{
            Name:        mbox.Mailbox,
            UnreadCount: unseen,
            TotalCount:  total,
        })
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(mailboxes)
}

