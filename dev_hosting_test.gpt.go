// dev_hosting_test.gpt.go
package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func devRequest(method, origin string) *http.Request {
	r := httptest.NewRequest(method, "http://"+devRunHost+"/kept/?raw=a%2Fb", nil)
	if origin != "" {
		r.Header.Set("X-CS-Public-Origin", origin)
	}
	return r
}

func TestFixedDevOriginalLinkRoutingRetainsGetHeadAndQuery(t *testing.T) {
	original := newRouter(map[string]string{"/kept": "https://example.com/target"},
		parseLinkHosts("dev.tryc.ai,dev-www.tryc.ai"))
	handler := newServer("", original).Handler
	for _, method := range []string{"GET", "HEAD"} {
		for _, host := range []string{"dev.tryc.ai", "dev-www.tryc.ai"} {
			request := devRequest(method, "https://"+host)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusFound ||
				response.Header().Get("Location") != "https://example.com/target?raw=a%2Fb" {
				t.Fatalf("original link routing differed: status=%d location=%q",
					response.Code, response.Header().Get("Location"))
			}
			if request.Host != devRunHost {
				t.Fatal("adapter mutated the original request")
			}
			if response.Body.Len() != 0 || response.Header().Get("Content-Length") != "0" {
				t.Fatal("original empty redirect framing changed")
			}
		}
	}
}

func TestEveryRetainedTrycAliasUsesOriginalDevTargetPathAndQuery(t *testing.T) {
	handler := newServer("", newRouter(map[string]string{},
		parseLinkHosts("dev.tryc.ai,dev-www.tryc.ai"))).Handler
	targets := map[string]string{
		"dev-admin.tryc.ai":        "dev-admin.trycopilot.ai",
		"dev-api.tryc.ai":          "dev-api.trycopilot.ai",
		"dev-auth.tryc.ai":         "dev-auth.trycopilot.ai",
		"dev-chat.tryc.ai":         "dev-chat.trycopilot.ai",
		"dev-chrome-relay.tryc.ai": "dev-chrome-relay.trycopilot.ai",
		"dev-hello.tryc.ai":        "dev-hello.trycopilot.ai",
		"dev-live-scribe.tryc.ai":  "dev-live-scribe.trycopilot.ai",
		"dev-mesh-layer.tryc.ai":   "dev-mesh-layer.trycopilot.ai",
		"dev-mesh-share.tryc.ai":   "dev-mesh-share.trycopilot.ai",
		"dev-mesh.tryc.ai":         "dev-mesh.trycopilot.ai",
		"dev-my.tryc.ai":           "dev-my.trycopilot.ai",
		"dev-my2.tryc.ai":          "dev-my2.trycopilot.ai",
		"dev-new.tryc.ai":          "dev-new.trycopilot.ai",
		"dev-ocr.tryc.ai":          "dev-ocr.trycopilot.ai",
		"dev-overland.tryc.ai":     "dev-overland.trycopilot.ai",
		"dev-scribe.tryc.ai":       "dev-scribe.trycopilot.ai",
		"dev-status.tryc.ai":       "dev-status.trycopilot.ai",
		"dev-ww2.tryc.ai":          "dev-ww2.trycopilot.ai",
		"dev-www.tryc.ai":          "dev-www.trycopilot.ai",
		"dev.tryc.ai":              "dev.trycopilot.ai",
	}
	for host, target := range targets {
		for _, method := range []string{"GET", "HEAD"} {
			request := devRequest(method, "https://"+host)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusMovedPermanently ||
				response.Header().Get("Location") != "https://"+target+"/kept/?raw=a%2Fb" {
				t.Fatalf("retained alias %s lost original Dev target/path/query: %d %q",
					host, response.Code, response.Header().Get("Location"))
			}
			if method == "HEAD" && response.Body.Len() != 0 {
				t.Fatal("original HEAD redirect body changed")
			}
		}
	}
}

func TestFixedDevRefusesMissingDuplicateUnroutedAndForeignAuthority(t *testing.T) {
	effects := 0
	handler := newServer("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		effects++
	})).Handler
	for _, origin := range []string{
		"", "https://tryc.ai", "https://foreign.example",
		"https://dev.tryc.ai/", "https://dev.tryc.ai:443",
		"https://dev.tryc.ai@foreign.example", "https://dev-tryc.ai",
		"https://dev-tools.tryc.ai", "https://dev-inactive.tryc.ai",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, devRequest("GET", origin))
		if response.Code != http.StatusForbidden {
			t.Fatalf("unadmitted origin returned %d", response.Code)
		}
	}
	for _, host := range []string{"dev.tryc.ai", "foreign.example", devRunHost + ":8080"} {
		request := devRequest("GET", "https://dev.tryc.ai")
		request.Host = host
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("foreign transport returned %d", response.Code)
		}
	}
	request := devRequest("GET", "https://dev.tryc.ai")
	request.Header.Add("X-CS-Public-Origin", "https://dev.tryc.ai")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || effects != 0 {
		t.Fatal("untrusted request reached the original router")
	}
}

func TestFixedDevOriginalMethodRefusalAndHealthRemain(t *testing.T) {
	handler := newServer("", newRouter(map[string]string{},
		parseLinkHosts("dev.tryc.ai,dev-www.tryc.ai"))).Handler
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, devRequest("POST", "https://dev.tryc.ai"))
	if response.Code != http.StatusMethodNotAllowed ||
		response.Header().Get("Allow") != "GET, HEAD" {
		t.Fatal("original method refusal changed")
	}
	request := devRequest("GET", "https://dev.tryc.ai")
	request.URL.Path = "/health/"
	request.URL.RawQuery = ""
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "ok\n" {
		t.Fatal("original health changed")
	}
}

func TestFixedDevArgumentsCannotSelectAnotherOriginOrListener(t *testing.T) {
	args, ok := applicationArgs(nil)
	if !ok || !reflect.DeepEqual(args, []string{
		"--host=0.0.0.0", "--port=8080", "--link-hosts=dev.tryc.ai,dev-www.tryc.ai",
	}) {
		t.Fatal("fixed launch changed")
	}
	for _, foreign := range [][]string{
		{"--host=foreign"}, {"--link-hosts=foreign.example"}, {"--healthcheck"},
	} {
		if _, ok := applicationArgs(foreign); ok {
			t.Fatal("foreign arguments admitted")
		}
	}
}

func TestFixedDevGatewayDiscoveryHasNoPublicOrigin(t *testing.T) {
	server := httptest.NewServer(newServer("", newRouter(map[string]string{},
		parseLinkHosts("dev.tryc.ai,dev-www.tryc.ai"))).Handler)
	defer server.Close()
	client := &http.Client{Timeout: 2 * time.Second}
	request, err := http.NewRequest(http.MethodGet, server.URL+"/health/", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = devRunHost
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4096))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || string(body) != "ok\n" {
		t.Fatal("original gateway health discovery failed without public origin")
	}
}

func TestFixedDevHealthExceptionRefusesQueriesBodiesAndOtherMethods(t *testing.T) {
	effects := 0
	handler := newServer("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		effects++
	})).Handler
	for _, test := range []struct{ method, target, body string }{
		{"GET", "/", ""},
		{"GET", "/health/?probe=1", ""},
		{"GET", "/health/", "x"},
		{"HEAD", "/health/", ""},
		{"POST", "/health/", ""},
		{"GET", "/health", ""},
	} {
		request := httptest.NewRequest(test.method, "http://"+devRunHost+test.target,
			strings.NewReader(test.body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || effects != 0 {
			t.Fatal("request outside empty GET health bypassed fixed origin admission")
		}
	}
}
