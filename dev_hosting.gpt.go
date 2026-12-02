// dev_hosting.gpt.go
package main

import (
	"net/http"
	"strings"
)

const devRunHost = "cs-dev-tryc-153089361096.us-central1.run.app"

// Only the separately compiled Dev target uses these fixed arguments.
func applicationArgs(args []string) ([]string, bool) {
	if len(args) != 0 {
		return nil, false
	}
	return []string{"--host=0.0.0.0", "--port=8080", "--link-hosts=dev.tryc.ai,dev-www.tryc.ai"}, true
}

func fixedDevPublicHost(origin string) (string, bool) {
	host, ok := strings.CutPrefix(origin, "https://")
	if !ok || strings.ContainsAny(host, "/?#@:\\") || len(host) > maxHostLen {
		return "", false
	}
	// These are the exact current retained Dev routes owned by Tryc.
	switch host {
	case "dev-admin.tryc.ai",
		"dev-api.tryc.ai",
		"dev-auth.tryc.ai",
		"dev-chat.tryc.ai",
		"dev-chrome-relay.tryc.ai",
		"dev-hello.tryc.ai",
		"dev-live-scribe.tryc.ai",
		"dev-mesh-layer.tryc.ai",
		"dev-mesh-share.tryc.ai",
		"dev-mesh.tryc.ai",
		"dev-my.tryc.ai",
		"dev-my2.tryc.ai",
		"dev-new.tryc.ai",
		"dev-ocr.tryc.ai",
		"dev-overland.tryc.ai",
		"dev-scribe.tryc.ai",
		"dev-status.tryc.ai",
		"dev-ww2.tryc.ai",
		"dev-www.tryc.ai",
		"dev.tryc.ai":
		return host, true
	default:
		return "", false
	}
}

func applicationHandler(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.RequestURI() == "/health/" &&
			r.ContentLength == 0 && len(r.TransferEncoding) == 0 &&
			(r.Body == nil || r.Body == http.NoBody) {
			handler.ServeHTTP(w, r)
			return
		}
		// Native deployment must prove gateway-exclusive Cloud Run invocation,
		// including project-level grants and alternate direct ingress paths.
		// This normalization does not authenticate an arbitrary origin header.
		origins := r.Header.Values("X-CS-Public-Origin")
		if (r.Host != devRunHost && r.Host != devRunHost+":443") || len(origins) != 1 {
			http.Error(w, "fixed Dev gateway origin required", http.StatusForbidden)
			return
		}
		publicHost, ok := fixedDevPublicHost(origins[0])
		if !ok {
			http.Error(w, "fixed Dev gateway origin required", http.StatusForbidden)
			return
		}
		normalized := r.Clone(r.Context())
		normalized.Host = publicHost
		handler.ServeHTTP(w, normalized)
	})
}
