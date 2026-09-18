package model

import "time"

type MailUser struct {
    Address      string
    Name         string
    NamedAddress string
}

type Mail struct {
    From       MailUser
    To         []MailUser
    Body       Body
    Subject    string
    BCC        []MailUser
    CC         []MailUser
    Attachment []MailUser
    Time       time.Time // sent or received time
}

type Body struct {
    HTML string
    Text string
}

