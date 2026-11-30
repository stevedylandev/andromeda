package main

import (
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stevedylandev/andromeda/pkg/auth"
)

func TestAuthenticatedWebPages(t *testing.T) {
	db := testDB(t)
	sessions := &auth.Store{DB: db, CookieName: "jeeves_test"}
	if err := sessions.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.New("jeeves").Funcs(template.FuncMap{"formatTime": formatTime}).ParseFS(appFS, "templates/*.html"))
	app := &App{
		DB:           db,
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		Templates:    tmpl,
		Sessions:     sessions,
		Password:     "test-password",
		Models:       []string{"test/model"},
		DefaultModel: "test/model",
	}
	server := httptest.NewServer(app.routes())
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.Request.URL.Path != "/login" {
		t.Fatalf("unauthenticated path = %q", response.Request.URL.Path)
	}

	form := url.Values{"password": {"test-password"}}
	request, _ := http.NewRequest(http.MethodPost, server.URL+"/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusSeeOther || len(response.Cookies()) == 0 {
		t.Fatalf("login status = %d, cookies = %#v", response.StatusCode, response.Cookies())
	}
	cookie := response.Cookies()[0]

	request, _ = http.NewRequest(http.MethodGet, server.URL+"/", nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "How may I be of service?") {
		t.Fatalf("index status = %d, body = %s", response.StatusCode, body)
	}

	request, _ = http.NewRequest(http.MethodPost, server.URL+"/conversations", nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	location := response.Header.Get("Location")
	if response.StatusCode != http.StatusSeeOther || !strings.HasPrefix(location, "/conversations/") {
		t.Fatalf("create status = %d, location = %q", response.StatusCode, location)
	}

	request, _ = http.NewRequest(http.MethodGet, server.URL+location, nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), `id="composer"`) || !strings.Contains(string(body), "Jeeves is standing by") {
		t.Fatalf("chat status = %d, body = %s", response.StatusCode, body)
	}
	if !strings.Contains(string(body), "No conversations yet") {
		t.Fatalf("empty conversation should be hidden from the sidebar: %s", body)
	}
	if !strings.Contains(string(body), `<details class="rename">`) || !strings.Contains(string(body), ">Save</button>") {
		t.Fatalf("rename toggle missing from chat header: %s", body)
	}

	form = url.Values{"title": {"  Tea   arrangements "}}
	request, _ = http.NewRequest(http.MethodPost, server.URL+location+"/rename", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusSeeOther || !strings.HasPrefix(response.Header.Get("Location"), location+"?success=") {
		t.Fatalf("rename status = %d, location = %q", response.StatusCode, response.Header.Get("Location"))
	}

	request, _ = http.NewRequest(http.MethodGet, server.URL+location, nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "Tea arrangements") {
		t.Fatalf("renamed chat status = %d, body = %s", response.StatusCode, body)
	}
}

func TestShareConversationPublicPage(t *testing.T) {
	db := testDB(t)
	sessions := &auth.Store{DB: db, CookieName: "jeeves_test"}
	if err := sessions.EnsureSchema(); err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.New("jeeves").Funcs(template.FuncMap{"formatTime": formatTime}).ParseFS(appFS, "templates/*.html"))
	app := &App{
		DB:           db,
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		Templates:    tmpl,
		Sessions:     sessions,
		Password:     "test-password",
		Models:       []string{"test/model"},
		DefaultModel: "test/model",
	}
	server := httptest.NewServer(app.routes())
	defer server.Close()

	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createMessage(db, conversation.ID, "user", "Tea arrangements", "", nil); err != nil {
		t.Fatal(err)
	}

	// A private conversation's public page is a 404, with or without a session.
	for _, cookie := range []*http.Cookie{nil, {Name: "jeeves_test", Value: "bogus"}} {
		request, _ := http.NewRequest(http.MethodGet, server.URL+"/j/"+conversation.ShortID, nil)
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response, err := http.DefaultTransport.RoundTrip(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("private public page status = %d", response.StatusCode)
		}
	}

	form := url.Values{"password": {"test-password"}}
	request, _ := http.NewRequest(http.MethodPost, server.URL+"/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	cookie := response.Cookies()[0]

	// The share toggle publishes the conversation.
	request, _ = http.NewRequest(http.MethodPost, server.URL+"/conversations/"+conversation.ShortID+"/share", nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	location := response.Header.Get("Location")
	if response.StatusCode != http.StatusSeeOther || !strings.HasPrefix(location, "/conversations/"+conversation.ShortID+"?success=") {
		t.Fatalf("share status = %d, location = %q", response.StatusCode, location)
	}

	// The chat page now offers the public link and a way back to private.
	request, _ = http.NewRequest(http.MethodGet, server.URL+"/conversations/"+conversation.ShortID, nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK ||
		!strings.Contains(string(body), "Stop sharing") ||
		!strings.Contains(string(body), `id="copy-share-link"`) ||
		!strings.Contains(string(body), "Copy link") {
		t.Fatalf("shared chat page status = %d, body = %s", response.StatusCode, body)
	}

	// The public page renders the conversation without a session, composer, or actions.
	request, _ = http.NewRequest(http.MethodGet, server.URL+"/j/"+conversation.ShortID, nil)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK ||
		!strings.Contains(string(body), "Shared conversation") ||
		!strings.Contains(string(body), "Tea arrangements") {
		t.Fatalf("public page status = %d, body = %s", response.StatusCode, body)
	}
	if strings.Contains(string(body), `id="composer"`) ||
		strings.Contains(string(body), "Stop sharing") ||
		strings.Contains(string(body), ">Delete</button>") {
		t.Fatalf("public page exposes owner controls: %s", body)
	}

	// Sharing again makes the conversation private and the link stops working.
	request, _ = http.NewRequest(http.MethodPost, server.URL+"/conversations/"+conversation.ShortID+"/share", nil)
	request.AddCookie(cookie)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("unshare status = %d", response.StatusCode)
	}
	request, _ = http.NewRequest(http.MethodGet, server.URL+"/j/"+conversation.ShortID, nil)
	response, err = http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unshared public page status = %d", response.StatusCode)
	}
}
