package middleware

import (
    "context"
    "fmt"
    "net/http"
    "strings"

    "git.jelius.dev/jelius-sama/mail/internal/api"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/service/auth"
    "github.com/golang-jwt/jwt/v5"
)

// NotRequireAuth is a middleware that allows only unauthenticated users.
// If the user has a valid auth token, they are redirected to the home page.
func NotRequireAuth(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var cookie, err = r.Cookie("auth_token")

        // If no cookie exists, allow access to the unprotected route
        if err != nil {
            next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), config.MiddlewareContextIdent, false)))
            return
        }

        var claims = &auth.AuthClaims{}

        // Parse and validate the JWT signature
        var parsed, jwtParseErr = jwt.ParseWithClaims(cookie.Value, claims, func(t *jwt.Token) (any, error) {
            if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
                return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
            }
            return config.AppConfig.Server.JWTToken, nil
        })

        // If token is invalid or expired, allow access to the unprotected route
        if jwtParseErr != nil || !parsed.Valid {
            next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), config.MiddlewareContextIdent, false)))
            return
        }

        if subject, err := claims.GetSubject(); true {
            // If subject is not authenticated or error occurred, allow access
            if subject != auth.StageAuthenticated.String() || err != nil {
                next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), config.MiddlewareContextIdent, false)))
                return
            }
        }

        // User is authenticated, redirect to home page
        if !strings.Contains(r.URL.Path, "/api/") {
            if r.Header.Get("HX-Request") == "true" {
                w.Header().Set("HX-Redirect", "/")
                w.WriteHeader(http.StatusOK)
            } else {
                // Standard non-htmx browser redirect
                http.Redirect(w, r, "/", http.StatusSeeOther)
            }
        } else {
            api.Error(w, config.ErrorResponse{
                Code:    http.StatusBadRequest,
                Message: "Invalid attempt to re-authenticate",
            })
        }
    })
}

