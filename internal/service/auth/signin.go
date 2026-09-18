package auth

import (
    "fmt"
    "net/http"
    "strings"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    "git.jelius.dev/jelius-sama/mail/template/page/signin"
    "git.jelius.dev/jelius-sama/mail/util"
    "github.com/golang-jwt/jwt/v5"
)

var (
    OTPTTL         = 5 * time.Minute // how long a mailed OTP stays valid
    AuthTokenTTL   = 365 * 24 * time.Hour
    AuthCookieName = "auth_token"
)

type Stage uint8

const (
    StageEmailPass Stage = iota
    StageAuthenticated
)

func (s Stage) String() string {
    switch s {
    case StageAuthenticated:
        return "stage-authenticated"
    case StageEmailPass:
        return "stage-email-pass"
    default:
        return "stage-unknown"
    }
}

// OTPClaims is what gets signed into the stage-1 cookie right after a
// correct password
type OTPClaims struct {
    // NOTE: Currenly account configure at index 0 in ini file is default
    // account, maybe use the email embedded in token as default?
    Email string `json:"email"`
    OTP   string `json:"otp"`
    jwt.RegisteredClaims
}

// AuthClaims is what gets signed into the final, year-long auth cookie
// once the OTP has been verified.
type AuthClaims struct {
    Email string `json:"email"`
    jwt.RegisteredClaims
}

func SingIn(w http.ResponseWriter, r *http.Request) {
    if err := r.ParseForm(); err != nil {
        http.Error(w, "invalid form", http.StatusBadRequest)
        return
    }

    var email = strings.TrimSpace(r.PostFormValue("email"))
    var password = r.PostFormValue("password")

    if len(email) == 0 || len(password) == 0 {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Either email/password or both are empty",
            Error:   nil,
        })
        return
    }

    if email != config.AppConfig.Server.AdminEmail {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "invalid credentials",
            Error:   nil,
        })
        return
    }

    if ok := util.VerifySHA512Hex(password, config.AppConfig.Server.AdminPassword); !ok {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "invalid credentials",
            Error:   nil,
        })
        return
    }

    var otp = util.GenerateOTP()
    var claims = OTPClaims{
        Email: email,
        OTP:   otp,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(OTPTTL)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Subject:   StageEmailPass.String(),
        },
    }

    var signed, err = jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString(config.AppConfig.Server.JWTToken)
    if err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Something went wrong",
            Error:   err,
        })
        return
    }

    if _, err := util.SendMail(model.Mail{
        From:    config.AppConfig.Server.NoReply,
        To:      []model.MailUser{config.AppConfig.Account[0].User}, // NOTE: Line 25-26, not sure what this means anymore, check commit history.
        Subject: "Your auth token",
        Body: model.Body{
            HTML: fmt.Sprintf("<html><h1>%s<h1></html>", otp),
        },
        CC:  nil, // NOTE: maybe cc to all configured accounts?
        BCC: nil,
    }, nil); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Something went wrong",
            Error:   err,
        })
        return
    }

    http.SetCookie(w, &http.Cookie{
        Name:     AuthCookieName,
        Value:    signed,
        Path:     "/",
        HttpOnly: true,
        Secure:   true,
        SameSite: http.SameSiteStrictMode,
        MaxAge:   int(OTPTTL.Seconds()),
    })

    w.Header().Set("Content-Type", "text/html; charset=utf-8")
    w.WriteHeader(http.StatusAccepted)
    signin.OtpFragment().Render(r.Context(), w)
}

func VerifyOTP(w http.ResponseWriter, r *http.Request) {
    var cookie, err = r.Cookie(AuthCookieName)
    if err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Authenticate yourself first",
            Error:   err,
        })
        return
    }

    var claims = &OTPClaims{}
    var parsed, jwtParseErr = jwt.ParseWithClaims(cookie.Value, claims, func(t *jwt.Token) (any, error) {
        if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
        }
        return config.AppConfig.Server.JWTToken, nil
    })

    if jwtParseErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "Malformed or mismatched token schema structure",
            Error:   nil,
        })
        return
    }

    if subject, err := claims.GetSubject(); true {
        if subject != StageEmailPass.String() || err != nil {
            api.Error(w, config.ErrorResponse{
                Code:    http.StatusForbidden,
                Message: "Bad request",
                Error:   nil,
            })
            return
        }
    }

    // if our initial assumption was correct but token has expired
    if !parsed.Valid {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "Token is no longer valid",
            Error:   nil,
        })
        return
    }

    if err := r.ParseForm(); err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "incorrect otp",
            Error:   nil,
        })
        return
    }

    if entered := strings.TrimSpace(r.PostFormValue("otp")); entered != claims.OTP {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "incorrect otp",
            Error:   nil,
        })
        return
    }

    var token = jwt.NewWithClaims(jwt.SigningMethodHS512, AuthClaims{
        Email: claims.Email,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(AuthTokenTTL)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Subject:   StageAuthenticated.String(),
        },
    })

    var signed, signErr = token.SignedString(config.AppConfig.Server.JWTToken)
    if signErr != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Something went wrong",
            Error:   signErr,
        })
        return
    }

    http.SetCookie(w, &http.Cookie{
        Name:     AuthCookieName,
        Value:    signed,
        Path:     "/",
        HttpOnly: true,
        Secure:   true,
        SameSite: http.SameSiteStrictMode,
        MaxAge:   int(AuthTokenTTL.Seconds()),
    })

    if r.Header.Get("HX-Request") == "true" {
        w.Header().Set("HX-Redirect", "/")
        w.WriteHeader(http.StatusOK)
    } else {
        // Standard non-htmx browser redirect
        http.Redirect(w, r, "/", http.StatusSeeOther)
    }
}

