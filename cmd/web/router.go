package main

import (
    "net/http"
    "strings"

    "git.jelius.dev/jelius-sama/mail/internal/api/v1"
    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/middleware"
    "git.jelius.dev/jelius-sama/mail/internal/service/auth"
    "git.jelius.dev/jelius-sama/mail/template/page"
    "git.jelius.dev/jelius-sama/mail/template/page/mailbox"
    "git.jelius.dev/jelius-sama/mail/template/page/notfound"
    "git.jelius.dev/jelius-sama/mail/template/page/profile"
    "git.jelius.dev/jelius-sama/mail/template/page/read"
    "git.jelius.dev/jelius-sama/mail/template/page/signin"
    "git.jelius.dev/jelius-sama/mail/template/primitive"

    "github.com/a-h/templ"
)

func Router() *http.ServeMux {
    var mux = http.NewServeMux()

    var assetHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if config.EVEnv.Get().Value == config.EMDev.String() {
            w.Header().Set("Cache-Control", "no-store")
        } else {
            w.Header().Set("Cache-Control", "public, max-age=31536000")
        }
        http.FileServer(http.Dir("./assets")).ServeHTTP(w, r)
    })

    mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var path = r.URL.Path

        if strings.HasPrefix(path, "/assets/") {
            http.StripPrefix("/assets/", assetHandler).ServeHTTP(w, r)
            return
        }

        middleware.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            var pageCtx page.PageContext
            pageCtx.DetermineRenderMode(r)

            var segments = strings.Split(strings.Trim(path, "/"), "/")
            if path == "/" {
                segments = nil
            }

            switch {
            case len(segments) == 0:
                // `/`
                templ.Handler(mailbox.Page(&pageCtx, new("INBOX")), templ.WithStreaming()).ServeHTTP(w, r)

            case len(segments) == 2 && segments[0] == "mailbox":
                // `/mailbox/{mailbox}`
                var box = strings.Title(segments[1])
                templ.Handler(mailbox.Page(&pageCtx, &box), templ.WithStreaming()).ServeHTTP(w, r)

            case len(segments) == 3 && segments[1] == "read":
                // `/{mailbox}/read/{uid}`
                var box = strings.Title(segments[0])
                var uid = strings.Title(segments[2])
                templ.Handler(read.Page(&pageCtx, &box, &uid), templ.WithStreaming()).ServeHTTP(w, r)

            default:
                // TODO: Make HTMX render the 404 component
                templ.Handler(notfound.Page(&pageCtx), templ.WithStreaming()).ServeHTTP(w, r)
            }
        })).ServeHTTP(w, r)
    }))

    mux.Handle("GET /mailbox/{mailbox}", middleware.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var page page.PageContext = page.PageContext{}
        page.DetermineRenderMode(r)
        var box = strings.Title(r.PathValue("mailbox"))

        templ.Handler(mailbox.Page(&page, &box), templ.WithStreaming()).ServeHTTP(w, r)
    })))

    // Wrapped Profile
    mux.Handle("GET /profile", middleware.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var page page.PageContext = page.PageContext{}
        page.DetermineRenderMode(r)
        templ.Handler(profile.Page(&page), templ.WithStreaming()).ServeHTTP(w, r)
    })))

    mux.Handle("GET /sign-in", middleware.NotRequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var page page.PageContext = page.PageContext{}
        page.DetermineRenderMode(r)
        templ.Handler(signin.Page(&page), templ.WithStreaming()).ServeHTTP(w, r)
    })))

    // The component JS bundle (hashed name plus the shadcn-templ.js alias).
    mux.Handle("GET /component/{bundle}", primitive.ScriptsHandler())

    // TODO: Fix this multiplexer quirk
    // ❯ curl -I http://localhost:5000/api/v1/accounts/1/mailboxes/
    // HTTP/1.1 200 OK
    // Content-Type: text/html; charset=utf-8
    // Date: Mon, 07 Sep 2026 18:24:13 GMT
    // ❯ curl -I http://localhost:5000/api/v1/accounts/1/mailboxes/
    // HTTP/1.1 200 OK
    // Content-Type: text/html; charset=utf-8
    // Date: Mon, 07 Sep 2026 18:24:16 GMT

    mux.Handle("GET /api/v1/accounts/{account_id}/mailboxes", middleware.RequireAuth(http.HandlerFunc(v1.ListMailboxes)))
    mux.Handle("GET /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages", middleware.RequireAuth(http.HandlerFunc(v1.ListMessages)))
    mux.Handle("GET /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages/{uid}/read", middleware.RequireAuth(http.HandlerFunc(v1.ReadMessage)))
    // TODO: Test these API endpoints, the above ones are tested
    mux.Handle("PATCH /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages/{uid}/update/flags", middleware.RequireAuth(http.HandlerFunc(v1.UpdateFlags)))
    mux.Handle("PATCH /api/v1/accounts/{account_id}/mailboxes/{mailbox}/messages/{uid}/update/move", middleware.RequireAuth(http.HandlerFunc(v1.MoveMessage)))
    mux.Handle("POST /api/v1/accounts/{account_id}/send", middleware.RequireAuth(http.HandlerFunc(v1.SendMessage)))
    mux.Handle("POST /api/v1/accounts/{account_id}/draft", middleware.RequireAuth(http.HandlerFunc(v1.DraftMessage)))

    mux.Handle("POST /api/service/auth/sign-in", middleware.NotRequireAuth(http.HandlerFunc(auth.SingIn)))
    mux.Handle("POST /api/service/auth/verify-otp", middleware.NotRequireAuth(http.HandlerFunc(auth.VerifyOTP)))

    return mux
}

