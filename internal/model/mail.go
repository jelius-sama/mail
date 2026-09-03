package model

import (
    "net/mail"
    "time"
)

// TODO: Strictly type whatever data we can extract from IMAP
// TODO: Read RFC standard
// NOTE: Written by AI BTW, potentially has a lot of issues
type Mail struct {
    // Unique identifiers
    ID       string // Message-ID header value used for deduplication and indexing
    ThreadID string // Used to group conversations together

    // Envelope / Routing metadata
    From    *mail.Address   // Structured Sender containing Name and Address
    To      []*mail.Address // Primary recipients list
    Cc      []*mail.Address // Carbon copy recipients list
    Bcc     []*mail.Address // Blind carbon copy recipients list
    ReplyTo []*mail.Address // Explicit Reply-To address overrides

    // Core Header Content
    Title string    // Corresponds to the "Subject" header field
    Time  time.Time // Parsed from the "Date" header field

    // Message Payload
    BodyText string // Plain text representation of the email content
    BodyHTML string // Sanitized HTML representation of the email content

    // Attachments metadata
    Attachments []Attachment

    IsRead    bool
    IsStarred bool
    IsTrashed bool
    IsFlagged bool
}

// Attachment contains superficial metadata about files embedded within the message.
type Attachment struct {
    ID          string // Content-ID header for inline body images
    Filename    string // Provided name of the attached file
    ContentType string // MIME type descriptor (e.g., "application/pdf")
    Size        int64  // File size in bytes
}

// Snippet extracts a raw, space-normalized snippet of the text content.
// This allows UI components like cards to easily derive their "Description" field
// without needing to know how the underlying text parsing or clipping functions.
func (m *Mail) Snippet(maxLength int) string {
    if m.BodyText == "" {
        return ""
    }

    // Quick placeholder for a string truncation helper function.
    // In practice, you might strip multiple consecutive newlines or tabs here first.
    runes := []rune(m.BodyText)
    if len(runes) > maxLength {
        return string(runes[:maxLength]) + "..."
    }
    return string(runes)
}

