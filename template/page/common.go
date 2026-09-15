// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (c) 2026 Jelius Basumatary

package page

import (
    "net/http"
    "net/url"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/template/layout"
)

type TargetPart uint8

const (
    TPHead TargetPart = iota
    TPBody
    TPBoth
    TPUndefined
)

// PageContext holds metadata about the current request lifecycle
type PageContext struct {
    Metadata   *layout.Metadata
    IsPartial  bool
    TargetPart TargetPart
}

func (tp TargetPart) String() string {
    switch tp {
    case TPBody:
        return "body"
    case TPHead:
        return "head"
    case TPBoth:
        return "both"
    default:
        return ""
    }
}

func (tp TargetPart) Into(target string) TargetPart {
    switch target {
    case "body":
        return TPBody
    case "head":
        return TPHead
    case "both":
        return TPBoth
    default:
        return TPUndefined
    }
}

func (pc *PageContext) DetermineRenderMode(r *http.Request) {
    pc.Metadata = new(layout.Metadata{})

    if r.Header.Get("HX-Request") == "true" {
        pc.IsPartial = true

        var parsedURL, _ = url.Parse(r.Header.Get("HX-Current-URL"))

        if parsedURL.Path != r.URL.Path {
            pc.TargetPart = TPUndefined.Into(TPBoth.String())
        } else {
            pc.TargetPart = TPUndefined.Into(TPBody.String())
        }
        return
    }

    var isAuthenticated, ok = r.Context().Value(config.MiddlewareContextIdent).(bool)
    if !ok || !isAuthenticated {
        pc.Metadata.UserSignedIn = false
    } else {
        pc.Metadata.UserSignedIn = true
    }

    // Default to full page load
    pc.IsPartial = false
    pc.TargetPart = TPUndefined
}

