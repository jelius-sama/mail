package middleware

import (
    "context"
    "fmt"
    "net/http"
    "strings"
    "time"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/service/auth"
    "github.com/golang-jwt/jwt/v5"
    "github.com/jelius-sama/logger"
)

// RequireAuth is a middleware that verifies the stage-2 JWT auth cookie.
func RequireAuth(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var cookie, err = r.Cookie("auth_token")
        if err != nil {
            if strings.Contains(r.URL.Path, "/api/") {
                api.Error(w, config.ErrorResponse{
                    Code:    http.StatusUnauthorized,
                    Message: "Authenticate yourself first",
                    Error:   nil,
                })
                return
            } else {
                if r.Header.Get("HX-Request") == "true" {
                    w.Header().Set("HX-Redirect", "/sign-in")
                    w.WriteHeader(http.StatusOK)
                } else {
                    // Standard non-htmx browser redirect
                    http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
                }
                return
            }
        }

        var claims = &auth.AuthClaims{}

        // Parse and validate the JWT signature
        var parsed, jwtParseErr = jwt.ParseWithClaims(cookie.Value, claims, func(t *jwt.Token) (any, error) {
            if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
                return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
            }
            return config.AppConfig.Server.JWTToken, nil
        })

        if jwtParseErr != nil || !parsed.Valid {
            if strings.Contains(r.URL.Path, "/api/") {
                api.Error(w, config.ErrorResponse{
                    Code:    http.StatusUnauthorized,
                    Message: "Token is invalid or expired",
                    Error:   nil,
                })
                return
            } else {
                if r.Header.Get("HX-Request") == "true" {
                    w.Header().Set("HX-Redirect", "/sign-in")
                    w.WriteHeader(http.StatusOK)
                } else {
                    // Standard non-htmx browser redirect
                    http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
                }
                return
            }
        }

        if subject, err := claims.GetSubject(); true {
            if subject != auth.StageAuthenticated.String() || err != nil {
                if strings.Contains(r.URL.Path, "/api/") {
                    api.Error(w, config.ErrorResponse{
                        Code:    http.StatusForbidden,
                        Message: "Insufficient authentication level",
                        Error:   nil,
                    })
                    return
                } else {
                    if r.Header.Get("HX-Request") == "true" {
                        w.Header().Set("HX-Redirect", "/sign-in")
                        w.WriteHeader(http.StatusOK)
                    } else {
                        // Standard non-htmx browser redirect
                        http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
                    }
                    return
                }
            }
        }

        claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(auth.AuthTokenTTL))
        claims.IssuedAt = jwt.NewNumericDate(time.Now())

        // Re-sign the token with the updated claims
        var token = jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
        var signed, signErr = token.SignedString(config.AppConfig.Server.JWTToken)
        if signErr == nil {
            http.SetCookie(w, &http.Cookie{
                Name:     auth.AuthCookieName,
                Value:    signed,
                Path:     "/sign-in",
                HttpOnly: true,
                Secure:   true,
                SameSite: http.SameSiteStrictMode,
                MaxAge:   int(auth.AuthTokenTTL.Seconds()),
            })
        } else {
            logger.Error(signErr)
        }

        // Hand over to the protected route
        next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), config.MiddlewareContextIdent, true)))
    })
}

