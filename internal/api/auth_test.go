package api_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/api"
)

func TestAnAccountSignsTheInterfaceInWithoutAKey(t *testing.T) {
	t.Parallel()
	_, _, services := newAPIWithServices(t)
	handler := api.NewHandler(services, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))

	send := func(remote, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = remote
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		return recorder
	}
	const remote = "192.168.1.20:5000"

	status := send(remote, http.MethodGet, "/api/v1/auth/status", "")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"accountExists":false`) {
		t.Fatalf("GET /auth/status = %d %s, want 200 and no account", status.Code, status.Body)
	}

	setup := send(remote, http.MethodPost, "/api/v1/auth/setup", `{"username":"mathis","password":"correct horse"}`)
	cookies := setup.Result().Cookies()
	if setup.Code != http.StatusNoContent || len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("POST /auth/setup = %d, cookies %v, want 204 and one HttpOnly SameSite=Strict cookie", setup.Code, cookies)
	}
	if again := send(remote, http.MethodPost, "/api/v1/auth/setup", `{"username":"b","password":"correct horse"}`); again.Code != http.StatusConflict {
		t.Errorf("a second POST /auth/setup = %d, want 409", again.Code)
	}

	if got := send(remote, http.MethodGet, "/api/v1/media", "").Code; got != http.StatusUnauthorized {
		t.Errorf("GET /media signed out = %d, want 401", got)
	}
	if got := send(remote, http.MethodGet, "/api/v1/media", "", cookies[0]).Code; got != http.StatusOK {
		t.Errorf("GET /media signed in = %d, want 200", got)
	}
	if body := send(remote, http.MethodGet, "/api/v1/auth/status", "", cookies[0]).Body.String(); !strings.Contains(body, `"signedIn":true`) || !strings.Contains(body, `"required":true`) {
		t.Errorf("GET /auth/status signed in = %s, want signedIn and required", body)
	}
	if got := send(remote, http.MethodPost, "/api/v1/auth/login", `{"username":"mathis","password":"wrong password"}`).Code; got != http.StatusUnauthorized {
		t.Errorf("a wrong password = %d, want 401", got)
	}
	login := send(remote, http.MethodPost, "/api/v1/auth/login", `{"username":"mathis","password":"correct horse"}`)
	if login.Code != http.StatusNoContent || len(login.Result().Cookies()) != 1 {
		t.Fatalf("POST /auth/login = %d, want 204 and a cookie", login.Code)
	}

	if got := send(remote, http.MethodPost, "/api/v1/auth/logout", "", cookies[0]).Code; got != http.StatusNoContent {
		t.Errorf("POST /auth/logout = %d, want 204", got)
	}
	if got := send(remote, http.MethodGet, "/api/v1/media", "", cookies[0]).Code; got != http.StatusUnauthorized {
		t.Errorf("GET /media after sign-out = %d, want 401", got)
	}
	if got := send("127.0.0.1:5000", http.MethodGet, "/api/v1/media", "").Code; got != http.StatusOK {
		t.Errorf("GET /media from this machine = %d, want 200 without signing in", got)
	}
}
