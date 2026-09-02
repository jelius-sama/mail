package main

import (
    "git.jelius.dev/jelius-sama/mail/template/page"
    "git.jelius.dev/jelius-sama/mail/template/page/home"
    "git.jelius.dev/jelius-sama/mail/template/page/notfound"
    "git.jelius.dev/jelius-sama/mail/template/page/profile"
    "git.jelius.dev/jelius-sama/mail/template/primitive"
    "net/http"
    "os"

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

    return mux
}

