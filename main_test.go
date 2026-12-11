package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestTrackerSessionAndTasks(t *testing.T) {
	if _, err := loadConfig(); err != nil {
		t.Fatal(err)
	}
	writes := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		response := "{}"
		status := http.StatusOK
		switch r.URL.Path {
		case "/accounts:lookup":
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["idToken"] != "firebase-token" {
				status = http.StatusUnauthorized
			} else {
				response = `{"users":[{"localId":"student-a","displayName":"Студент"}]}`
			}
		case "/tasks/student-a.json":
			if got := r.URL.Query().Get("auth"); got != "firebase-token" {
				t.Fatalf("wrong Firebase credential: %q", got)
			}
			if r.Method == http.MethodPost {
				var payload struct {
					Title     string            `json:"title"`
					CreatedAt map[string]string `json:"createdAt"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload.Title != "<b>Доклад</b>" || payload.CreatedAt[".sv"] != "timestamp" {
					t.Fatalf("unexpected task: %+v", payload)
				}
				writes++
				response = `{"name":"new-task"}`
			} else if writes > 0 {
				response = `{"old":{"title":"Старая","subject":"История","createdAt":1},"new-task":{"title":"<b>Доклад</b>","subject":"История","dueDate":"2026-12-20","createdAt":2}}`
			} else {
				response = "null"
			}
		default:
			t.Fatalf("unexpected Firebase path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	app := makeServer(firebase{client: client, accountURL: "https://auth.example/accounts:lookup", databaseURL: "https://db.example"})
	handler := app.routes()
	var cookie *http.Cookie
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if path == "/tasks" && method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Войти через GitHub") {
		t.Fatalf("missing login page: %d", w.Code)
	}
	if w := request("POST", "/tasks", "title=demo"); w.Code != 303 || writes != 0 {
		t.Fatalf("anonymous write: status %d, writes %d", w.Code, writes)
	}
	if w := request("POST", "/session", `{"idToken":"wrong"}`); w.Code != 401 {
		t.Fatalf("invalid token returned %d", w.Code)
	}
	login := request("POST", "/session", `{"idToken":"firebase-token"}`)
	if login.Code != 204 || len(login.Result().Cookies()) != 1 {
		t.Fatalf("login returned %d", login.Code)
	}
	cookie = login.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.Value == "firebase-token" {
		t.Fatal("expected an opaque HttpOnly session cookie")
	}

	crossOrigin := httptest.NewRequest("POST", "/tasks", nil)
	crossOrigin.Header.Set("Sec-Fetch-Site", "cross-site")
	crossOrigin.AddCookie(cookie)
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, crossOrigin)
	if denied.Code != 403 {
		t.Fatalf("cross-origin write returned %d", denied.Code)
	}

	if w := request("POST", "/tasks", "title=hello&subject=abc&dueDate=2026-02-31"); w.Code != 422 || writes != 0 {
		t.Fatalf("invalid task: status %d, writes %d", w.Code, writes)
	}
	form := url.Values{"title": {" <b>Доклад</b> "}, "subject": {"История"}, "dueDate": {"2026-12-20"}}
	if w := request("POST", "/tasks", form.Encode()); w.Code != 303 || writes != 1 {
		t.Fatalf("create task: status %d, writes %d", w.Code, writes)
	}
	if w := request("GET", "/", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Студент") {
		t.Fatalf("missing dashboard: status %d", w.Code)
	}
	list := request("GET", "/tasks/list", "").Body.String()
	if strings.Contains(list, "<b>Доклад</b>") || !strings.Contains(list, "&lt;b&gt;Доклад&lt;/b&gt;") ||
		!strings.Contains(list, "20.12.2026") || strings.Index(list, "Доклад") > strings.Index(list, "Старая") {
		t.Fatalf("unexpected list: %s", list)
	}
	if w := request("POST", "/logout", ""); w.Code != 303 || w.Result().Cookies()[0].MaxAge != -1 {
		t.Fatalf("logout returned %d", w.Code)
	}
	if w := request("GET", "/tasks/list", ""); w.Code != 401 {
		t.Fatalf("old session still valid: %d", w.Code)
	}
}
