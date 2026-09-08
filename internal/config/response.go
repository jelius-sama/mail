package config

type ErrorResponse struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
    Error   error  `json:"-"` // not sent to the client
}

