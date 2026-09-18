package api

import (
    "encoding/json"
    "net/http"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "github.com/jelius-sama/logger"
)

func Error(w http.ResponseWriter, err config.ErrorResponse) {
    if w == nil && err.Error != nil {
        logger.Error(err.Error.Error())
        return
    }

    if err.Error != nil {
        logger.Error(err.Error.Error())
    }

    w.Header().Set("Content-Type", "application/json")

    // Check if the code is packed
    // Shift right by 22 to check if the top 10 bits match 207
    var extractedHeaderStatus = err.Code >> 22

    if extractedHeaderStatus == http.StatusMultiStatus {
        // It is a packed code!
        // Extract sub-statuses using an 11-bit mask (0x7FF = 2047 in decimal)
        var subStatus1 = (err.Code >> 11) & 0x7FF
        var subStatus2 = err.Code & 0x7FF

        // Set the HTTP header to 207
        w.WriteHeader(http.StatusMultiStatus)

        // Since 'Code' can only be a single int in `config.ErrorResponse`, we construct
        // a map to safely return the inner array under the "code" JSON key.
        responsePayload := map[string]any{
            "code":    []int{subStatus1, subStatus2},
            "message": err.Message,
        }

        json.NewEncoder(w).Encode(responsePayload)
    } else {
        // Regular behavior for normal status codes
        w.WriteHeader(err.Code)
        json.NewEncoder(w).Encode(err)
    }
}

