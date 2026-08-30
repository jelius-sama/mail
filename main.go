package main

import (
    "fmt"
    "io"
    "log"
    "strings"
    "time"

    "github.com/emersion/go-imap"
    "github.com/emersion/go-imap/client"
    "github.com/emersion/go-message/mail"
)

// IMAPClient wraps the go-imap client with custom methods
type IMAPClient struct {
    client *client.Client
    host   string
    port   int
}

// NewIMAPClient creates and connects to an IMAP server
func NewIMAPClient(host string, port int) (*IMAPClient, error) {
    // Connect to IMAP server (port 993 for IMAPS/SSL)
    c, err := client.DialTLS(fmt.Sprintf("%s:%d", host, port), nil)
    if err != nil {
        return nil, fmt.Errorf("failed to connect: %w", err)
    }

    return &IMAPClient{
        client: c,
        host:   host,
        port:   port,
    }, nil
}

// Login authenticates with username and password
func (ic *IMAPClient) Login(username, password string) error {
    if err := ic.client.Login(username, password); err != nil {
        return fmt.Errorf("login failed: %w", err)
    }
    log.Printf("Successfully logged in as %s\n", username)
    return nil
}

// ListMailboxes returns all mailboxes/folders
func (ic *IMAPClient) ListMailboxes() ([]string, error) {
    mailboxes := make([]string, 0)

    mailboxChan := make(chan *imap.MailboxInfo, 10)
    done := make(chan error, 1)

    go func() {
        done <- ic.client.List("", "*", mailboxChan)
    }()

    for m := range mailboxChan {
        mailboxes = append(mailboxes, m.Name)
        log.Printf("  Mailbox: %s (Attributes: %v)\n", m.Name, m.Attributes)
    }

    if err := <-done; err != nil {
        return nil, fmt.Errorf("failed to list mailboxes: %w", err)
    }

    return mailboxes, nil
}

// MailboxInfo holds info about a selected mailbox
type MailboxInfo struct {
    Name           string
    Exists         uint32 // Total messages
    Recent         uint32 // Recent messages
    Unseen         uint32 // Unread messages
    Flags          []string
    PermanentFlags []string
    UIDValidity    uint32
}

// SelectMailbox opens a mailbox for reading and returns its info
func (ic *IMAPClient) SelectMailbox(name string) (*MailboxInfo, error) {
    mbox, err := ic.client.Select(name, false) // false = read-write
    if err != nil {
        return nil, fmt.Errorf("failed to select mailbox %s: %w", name, err)
    }

    info := &MailboxInfo{
        Name:           mbox.Name,
        Exists:         mbox.Messages,
        Recent:         mbox.Recent,
        Unseen:         mbox.Unseen,
        Flags:          mbox.Flags,
        PermanentFlags: mbox.PermanentFlags,
        UIDValidity:    mbox.UidValidity,
    }

    log.Printf("Selected mailbox: %s (Messages: %d, Unseen: %d)\n", name, mbox.Messages, mbox.Unseen)
    return info, nil
}

// SearchCriteria defines what messages to search for
type SearchCriteria struct {
    Unseen  bool
    Seen    bool
    Since   string // RFC3501 date, e.g., "01-Jan-2024"
    Before  string
    From    string
    Subject string
}

// SearchMessages finds messages matching criteria.
// Uses UidSearch so returned identifiers are stable UIDs, not
// transient sequence numbers (which shift as the mailbox changes
// and are NOT the same number space as UIDs).
func (ic *IMAPClient) SearchMessages(criteria SearchCriteria) ([]uint32, error) {
    searchCriteria := &imap.SearchCriteria{}

    if criteria.Unseen {
        searchCriteria.WithoutFlags = []string{"\\Seen"}
    }
    if criteria.Seen {
        searchCriteria.WithFlags = []string{"\\Seen"}
    }

    uids, err := ic.client.UidSearch(searchCriteria)
    if err != nil {
        return nil, fmt.Errorf("search failed: %w", err)
    }

    log.Printf("Found %d messages matching criteria\n", len(uids))
    return uids, nil
}

// Message represents an email message
type Message struct {
    UID         uint32
    From        string
    To          []string
    Subject     string
    Date        string
    Flags       []string
    Body        string
    Attachments []string
}

// FetchMessages retrieves message details by UID range.
//
// Uses UidFetch (not Fetch) so the range is interpreted as UIDs, and
// fetches the body via BODY.PEEK[] (not RFC822/BODY[]). Per RFC 3501
// §6.4.5, fetching the body WITHOUT .PEEK is itself a request that
// implicitly sets \Seen on the server as a side effect of viewing the
// message — independent of any later explicit MarkAsRead/STORE call.
// That implicit flag change is what silently marked all fetched
// messages as read in the original version, not a bug in MarkAsRead.
func (ic *IMAPClient) FetchMessages(uidStart, uidEnd uint32) ([]Message, error) {
    seqSet := new(imap.SeqSet)
    seqSet.AddRange(uidStart, uidEnd)

    var section imap.BodySectionName
    section.Peek = true // BODY.PEEK[] instead of BODY[]/RFC822 - no implicit \Seen

    items := []imap.FetchItem{
        imap.FetchEnvelope,
        imap.FetchFlags,
        imap.FetchUid,
        section.FetchItem(),
    }

    messages := make([]Message, 0)
    messageChan := make(chan *imap.Message, 10)
    done := make(chan error, 1)

    go func() {
        done <- ic.client.UidFetch(seqSet, items, messageChan)
    }()

    for msg := range messageChan {
        parsed, err := ic.parseMessage(msg, &section)
        if err != nil {
            log.Printf("Warning: failed to parse message UID %d: %v\n", msg.Uid, err)
            continue
        }
        messages = append(messages, parsed)
    }

    if err := <-done; err != nil {
        return nil, fmt.Errorf("fetch failed: %w", err)
    }

    log.Printf("Fetched %d messages\n", len(messages))
    return messages, nil
}

// parseMessage extracts message details from an IMAP message.
// section must be the same *imap.BodySectionName used in the FetchItem
// list, so GetBody looks up the matching literal in msg.Body.
func (ic *IMAPClient) parseMessage(msg *imap.Message, section *imap.BodySectionName) (Message, error) {
    parsed := Message{
        UID:   msg.Uid,
        Flags: msg.Flags,
    }

    if msg.Envelope != nil {
        if len(msg.Envelope.From) > 0 {
            parsed.From = msg.Envelope.From[0].PersonalName
            if parsed.From == "" {
                parsed.From = fmt.Sprintf("%s@%s", msg.Envelope.From[0].MailboxName, msg.Envelope.From[0].HostName)
            }
        }
        for _, addr := range msg.Envelope.To {
            parsed.To = append(parsed.To, fmt.Sprintf("%s@%s", addr.MailboxName, addr.HostName))
        }
        parsed.Subject = msg.Envelope.Subject
        if msg.Envelope.Date.Year() > 1 {
            parsed.Date = msg.Envelope.Date.Format(time.RFC3339)
        }
    }

    r := msg.GetBody(section)
    if r == nil {
        // Envelope/flags-only fetches (no body section requested) land here too.
        return parsed, nil
    }

    mr, err := mail.CreateReader(r)
    if err != nil {
        return parsed, fmt.Errorf("failed to parse RFC822: %w", err)
    }

    for {
        part, err := mr.NextPart()
        if err == io.EOF {
            break
        }
        if err != nil {
            log.Printf("Error reading part: %v\n", err)
            break
        }

        switch h := part.Header.(type) {
        case *mail.InlineHeader:
            body, _ := io.ReadAll(part.Body)
            if parsed.Body == "" {
                parsed.Body = string(body)
            }

        case *mail.AttachmentHeader:
            filename, _ := h.Filename()
            parsed.Attachments = append(parsed.Attachments, filename)
        }
    }

    return parsed, nil
}

// MarkAsRead marks messages as read by UID.
// Uses UidStore so uids are interpreted as UIDs, matching the UIDs
// returned by SearchMessages/FetchMessages above.
func (ic *IMAPClient) MarkAsRead(uids ...uint32) error {
    if len(uids) == 0 {
        return nil
    }

    seqSet := new(imap.SeqSet)
    for _, uid := range uids {
        seqSet.AddNum(uid)
    }

    item := imap.FormatFlagsOp(imap.AddFlags, true)
    flags := []interface{}{"\\Seen"}

    if err := ic.client.UidStore(seqSet, item, flags, nil); err != nil {
        return fmt.Errorf("failed to mark as read: %w", err)
    }

    log.Printf("Marked %d messages as read\n", len(uids))
    return nil
}

// MarkAsUnread marks messages as unread
func (ic *IMAPClient) MarkAsUnread(uids ...uint32) error {
    if len(uids) == 0 {
        return nil
    }

    seqSet := new(imap.SeqSet)
    for _, uid := range uids {
        seqSet.AddNum(uid)
    }

    item := imap.FormatFlagsOp(imap.RemoveFlags, true)
    flags := []interface{}{"\\Seen"}

    if err := ic.client.UidStore(seqSet, item, flags, nil); err != nil {
        return fmt.Errorf("failed to mark as unread: %w", err)
    }

    log.Printf("Marked %d messages as unread\n", len(uids))
    return nil
}

// DeleteMessages marks messages for deletion (soft delete)
func (ic *IMAPClient) DeleteMessages(uids ...uint32) error {
    if len(uids) == 0 {
        return nil
    }

    seqSet := new(imap.SeqSet)
    for _, uid := range uids {
        seqSet.AddNum(uid)
    }

    item := imap.FormatFlagsOp(imap.AddFlags, true)
    flags := []interface{}{"\\Deleted"}

    if err := ic.client.UidStore(seqSet, item, flags, nil); err != nil {
        return fmt.Errorf("failed to delete messages: %w", err)
    }

    log.Printf("Marked %d messages as deleted\n", len(uids))
    return nil
}

// Expunge permanently deletes messages marked with \Deleted flag
func (ic *IMAPClient) Expunge() error {
    if err := ic.client.Expunge(nil); err != nil {
        return fmt.Errorf("expunge failed: %w", err)
    }
    log.Println("Expunged deleted messages")
    return nil
}

// Close terminates the IMAP connection
func (ic *IMAPClient) Close() error {
    if err := ic.client.Logout(); err != nil {
        return fmt.Errorf("logout failed: %w", err)
    }
    log.Println("Disconnected from IMAP server")
    return nil
}

// ============================================================================
// Example Usage
// ============================================================================

func main() {
    imapClient, err := NewIMAPClient("imap.jelius.dev", 993)
    if err != nil {
        log.Fatalf("Connection failed: %v\n", err)
    }
    defer imapClient.Close()

    if err := imapClient.Login("personal@jelius.dev", "SatoKazuma@2007"); err != nil {
        log.Fatalf("Login failed: %v\n", err)
    }

    fmt.Println("\n=== Listing Mailboxes ===")
    mailboxes, err := imapClient.ListMailboxes()
    if err != nil {
        log.Fatalf("Failed to list mailboxes: %v\n", err)
    }
    fmt.Printf("Found %d mailboxes\n", len(mailboxes))

    fmt.Println("\n=== Selecting INBOX ===")
    mboxInfo, err := imapClient.SelectMailbox("INBOX")
    if err != nil {
        log.Fatalf("Failed to select mailbox: %v\n", err)
    }
    fmt.Printf("Mailbox Info:\n")
    fmt.Printf("  Total messages: %d\n", mboxInfo.Exists)
    fmt.Printf("  Unseen: %d\n", mboxInfo.Unseen)
    fmt.Printf("  Flags: %v\n", mboxInfo.Flags)

    fmt.Println("\n=== Searching for Unread Messages ===")
    uids, err := imapClient.SearchMessages(SearchCriteria{Unseen: true})
    if err != nil {
        log.Fatalf("Search failed: %v\n", err)
    }

    fmt.Println("\n=== Fetching Messages (peek — flags unchanged) ===")
    if len(uids) > 0 {
        limit := len(uids)
        if limit > 5 {
            limit = 5
        }

        messages, err := imapClient.FetchMessages(uids[0], uids[limit-1])
        if err != nil {
            log.Fatalf("Fetch failed: %v\n", err)
        }

        for _, msg := range messages {
            fmt.Printf("\nMessage UID: %d\n", msg.UID)
            fmt.Printf("  From: %s\n", msg.From)
            fmt.Printf("  To: %s\n", strings.Join(msg.To, ", "))
            fmt.Printf("  Subject: %s\n", msg.Subject)
            fmt.Printf("  Date: %s\n", msg.Date)
            fmt.Printf("  Flags: %v\n", msg.Flags)
            if len(msg.Body) > 100 {
                fmt.Printf("  Body: %s...\n", msg.Body[:100])
            } else {
                fmt.Printf("  Body: %s\n", msg.Body)
            }
            if len(msg.Attachments) > 0 {
                fmt.Printf("  Attachments: %v\n", msg.Attachments)
            }
        }

        // Marking as read is now a deliberate, separate step from fetching -
        // fetching above never touched \Seen. Mirrors how aerc only marks a
        // message read when you actually open it, not when it's listed/synced.
        fmt.Println("\n=== Marking as Read ===")
        if err := imapClient.MarkAsRead(uids...); err != nil {
            log.Fatalf("Mark as read failed: %v\n", err)
        }
    }

    // Optional: permanently delete messages
    // fmt.Println("\n=== Deleting Messages ===")
    // if err := imapClient.DeleteMessages(uidToDelete); err != nil {
    // 	log.Fatalf("Delete failed: %v\n", err)
    // }
    // if err := imapClient.Expunge(); err != nil {
    // 	log.Fatalf("Expunge failed: %v\n", err)
    // }

    fmt.Println("\n=== Done ===")
}

