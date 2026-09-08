package v1

import (
    "net/http"
    "strings"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    "git.jelius.dev/jelius-sama/mail/pkg/libmailer"
    "github.com/emersion/go-imap/v2"
    "github.com/emersion/go-imap/v2/imapclient"
)

func parseNamedAddress(namedAddress string) string {
    if len(namedAddress) == 0 {
        return ""
    }

    if strings.Contains(namedAddress, "<") && strings.Contains(namedAddress, ">") {
        if name, found := strings.CutSuffix(namedAddress, " <"); found {
            return name
        } else {
            return ""
        }
    }

    return ""
}

func SendMessage(w http.ResponseWriter, r *http.Request) {
    var account, exists = config.AppConfig.Account[r.PathValue("account_id")]
    if !exists {
        inexistentAccount(w)
        return
    }

    var name = parseNamedAddress(account.NamedAddress)

    // TODO: use request body instead of hardcoding
    var rawEmailBytes, sendErr = libmailer.SendMail(model.Mail{
        From: model.MailUser{
            Address: account.Email,
            Name:    name,
        },
        To: model.MailUser{
            Address: "work@jelius.dev",
            Name:    "Jelius Basumatary",
        },
        // TODO: Use HTML to build a signature email style
        Body: model.Body{
            HTML: "<html><body><h1>This is a plain text message.</h1></body></html>",
        },
        Subject:    "Hello World",
        BCC:        nil,
        CC:         nil,
        Attachment: nil,
    })
    if sendErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to send mail",
            Error:   sendErr,
        })
        return
    }

    var client, dialErr = imapclient.DialTLS(formatIMAPDialAddress(), nil)
    if dialErr != nil {
        imapConErr(w, dialErr)
        return
    }

    defer client.Close()

    if err := client.Login(account.Email, account.Password).Wait(); err != nil {
        imapAuthErr(w, err)
        return
    }

    // We want the saved email to instantly appear as "Read" (\Seen) in the Sent folder.
    var options = &imap.AppendOptions{
        Flags: []imap.Flag{imap.FlagSeen},
        Time:  time.Now(),
    }

    // Start the APPEND command targeting the "Sent" folder.
    // We must provide the exact size of the payload upfront.
    var appendCmd = client.Append("Sent", int64(len(rawEmailBytes)), options)

    // Write the bytes to the server
    if _, err := appendCmd.Write(rawEmailBytes); err != nil {
        // FIXME: Maybe introduce a database to save failed sync attempts so that they can be synced at a later point?
        // Note that the mail is already sent at this point, however it won't appear in the client's "Sent" Mailbox
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to write to Sent folder",
            Error:   err,
        })
        return
    }

    // MUST close the writer to signal the end of the data stream
    if err := appendCmd.Close(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Failed to close append stream",
            Error:   err,
        })
        return
    }

    // Wait for the server to process and return an OK status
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

