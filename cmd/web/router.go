package main

import (
    "net/http"
    "os"

    v1 "git.jelius.dev/jelius-sama/mail/internal/api/v1"
    "git.jelius.dev/jelius-sama/mail/internal/service/auth"
    "git.jelius.dev/jelius-sama/mail/template/page"
    "git.jelius.dev/jelius-sama/mail/template/page/home"
    "git.jelius.dev/jelius-sama/mail/template/page/notfound"
    "git.jelius.dev/jelius-sama/mail/template/page/profile"
    "git.jelius.dev/jelius-sama/mail/template/primitive"

    "github.com/a-h/templ"
)

func Router() *http.ServeMux {
    var mux = http.NewServeMux()

    mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path != "/" {
            // TODO: Make HTMX render the 404 component
            // w.WriteHeader(http.StatusNotFound)
            var page page.PageContext = page.PageContext{}
            page.DetermineRenderMode(r)
            templ.Handler(notfound.Page(&page), templ.WithStreaming()).ServeHTTP(w, r)
            return
        }

        var page page.PageContext = page.PageContext{}
        page.DetermineRenderMode(r)
        templ.Handler(home.Page(&page), templ.WithStreaming()).ServeHTTP(w, r)
    })

    mux.HandleFunc("GET /profile", func(w http.ResponseWriter, r *http.Request) {
        var page page.PageContext = page.PageContext{}
        page.DetermineRenderMode(r)
        templ.Handler(profile.Page(&page), templ.WithStreaming()).ServeHTTP(w, r)
    })

    assetHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if os.Getenv("GO_ENV") != "production" {
            w.Header().Set("Cache-Control", "no-store")
        } else {
            w.Header().Set("Cache-Control", "public, max-age=31536000")
        }
        http.FileServer(http.Dir("./assets")).ServeHTTP(w, r)
    })

    mux.Handle("GET /assets/", http.StripPrefix("/assets/", assetHandler))

    // The component JS bundle (hashed name plus the shadcn-templ.js alias).
    mux.Handle("GET /component/{bundle}", component.ScriptsHandler())

    // TODO: Fix this multiplexer quirk
    // ❯ curl -I http://localhost:5000/api/v1/accounts/1/mailboxes/
    // HTTP/1.1 200 OK
    // Content-Type: text/html; charset=utf-8
    // Date: Mon, 07 Sep 2026 18:24:13 GMT
    // ❯ curl -I http://localhost:5000/api/v1/accounts/1/mailboxes/
    // HTTP/1.1 200 OK
    // Content-Type: text/html; charset=utf-8
    // Date: Mon, 07 Sep 2026 18:24:16 GMT

    mux.HandleFunc("GET /api/v1/accounts/{account_id}/mailboxes", v1.ListMailboxes)
    mux.HandleFunc("GET /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages", v1.ListMessages)
    mux.HandleFunc("GET /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages/{uid}/read", v1.ReadMessage)
    // TODO: Test these API endpoints, the above ones are tested
    mux.HandleFunc("PATCH /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages/{uid}/update/flags", v1.UpdateFlags)
    mux.HandleFunc("PATCH /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages/{uid}/update/move", v1.MoveMessage)
    mux.HandleFunc("POST /api/v1/accounts/{account_id}/send", v1.SendMessage)

    mux.HandleFunc("POST /api/service/auth/sign-in", auth.SingIn)
    mux.HandleFunc("POST /api/service/auth/verify-otp", auth.VerifyOTP)

    return mux
}

