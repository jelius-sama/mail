package main

import (
    "errors"
    "fmt"
    "net/http"
    "strings"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    "git.jelius.dev/jelius-sama/mail/util"
    "github.com/golang-jwt/jwt/v5"
)

var (
    otpTTL       = 5 * time.Minute // how long a mailed OTP stays valid
    authTokenTTL = 365 * 24 * time.Hour
)

// otpClaims is what gets signed into the stage-1 cookie right after a
// correct password
type otpClaims struct {
    // NOTE: Currenly account configure at index 0 in ini file is default
    // account, maybe use the email embedded in token as default?
    Email string `json:"email"`
    OTP   string `json:"otp"`
    jwt.RegisteredClaims
}

// authClaims is what gets signed into the final, year-long auth cookie
// once the OTP has been verified.
type authClaims struct {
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

    if email == config.AppConfig.Server.AdminEmail {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusUnauthorized,
            Message: "invalid credentials",
            Error:   nil,
        })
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
    var claims = otpClaims{
        Email: email,
        OTP:   otp,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(otpTTL)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Subject:   "otp-stage",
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

    if err := util.SendMail(model.Mail{
        From:    config.AppConfig.Server.NoReply,
        To:      config.AppConfig.Account[0].User, // NOTE: Line 25-26
        Subject: "Your auth token",
        Body: model.Body{
            HTML: fmt.Sprintf("<h1>%s<h1>", otp),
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
        Name:     "auth_token",
        Value:    signed,
        Path:     "/",
        HttpOnly: true,
        Secure:   true,
        SameSite: http.SameSiteStrictMode,
        MaxAge:   int(otpTTL.Seconds()),
    })

    w.WriteHeader(http.StatusNoContent)
}

func VerifyOTP(w http.ResponseWriter, r *http.Request) {
    var cookie, err = r.Cookie("auth_token")
    if err != nil {
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusBadRequest,
            Message: "Authenticate yourself first",
            Error:   err,
        })
        return
    }

    var claims = &otpClaims{}
    var parseJWT = func(c jwt.Claims) (*jwt.Token, error) {
        var p, err = jwt.ParseWithClaims(cookie.Value, c, func(t *jwt.Token) (any, error) {
            if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
                return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
            }
            return config.AppConfig.Server.JWTToken, nil
        })

        return p, err
    }

    // parse jwt token assuming it is from auth stage
    var parsed, jwtParseErr = parseJWT(claims)
    if jwtParseErr != nil {
        // if error is of type invalid type
        if errors.Is(jwtParseErr, jwt.ErrInvalidType) {
            // see if it's actually an auth token
            var _, err = parseJWT(new(authClaims{}))
            if err == nil {
                api.Error(w, config.ErrorResponse{
                    Code:    http.StatusBadRequest,
                    Message: "Bad attempt to re-authenticate",
                    Error:   nil,
                })
                return
            }

            // if not then it is malformed jwt token
            api.Error(w, config.ErrorResponse{
                Code:    http.StatusUnauthorized,
                Message: "Malformed or mismatched token schema structure",
                Error:   nil,
            })
            return
        }

        // if none of the above then something unexpected
        api.Error(w, config.ErrorResponse{
            Code:    http.StatusInternalServerError,
            Message: "Something went wrong",
            Error:   jwtParseErr, // logs error to server console
        })
        return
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

    var token = jwt.NewWithClaims(jwt.SigningMethodHS256, authClaims{
        Email: claims.Email,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(authTokenTTL)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Subject:   "auth",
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
        Name:     "auth_token",
        Value:    signed,
        Path:     "/",
        HttpOnly: true,
        Secure:   true,
        SameSite: http.SameSiteStrictMode,
        MaxAge:   int(authTokenTTL.Seconds()),
    })

    w.WriteHeader(http.StatusOK)
}

