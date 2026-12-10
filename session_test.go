package gobookmarks

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/securecookie"
)

// Test that GetSession clears outdated sessions and returns a fresh one.
func Test_GetSessionClearsOldVersion(t *testing.T) {
	Config.SessionName = "testsession"
	SessionStore = InitSessionStore([]byte("secret-key"))
	version = "current"

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()

	// create a session with an old version
	s, _ := SessionStore.New(req, Config.SessionName)
	s.Values["version"] = "old"
	s.Values["GithubUser"] = &User{Login: "old"}
	if err := s.Save(req, w); err != nil {
		t.Fatalf("save old session: %v", err)
	}
	cookie := w.Result().Cookies()[0]
	req.AddCookie(cookie)

	w = httptest.NewRecorder()
	newSession := GetSession(w, req)
	if newSession == nil {
		t.Fatalf("GetSession failed")
	}
	if len(newSession.Values) != 0 {
		t.Fatalf("expected empty session, got %#v", newSession.Values)
	}
	if h := w.Header().Get("Set-Cookie"); h == "" {
		t.Fatalf("expected Set-Cookie header to clear session")
	}
}

func TestSanitizeSessionErrorTypes(t *testing.T) {
	oldName, oldStore := Config.SessionName, SessionStore
	t.Cleanup(func() {
		Config.SessionName = oldName
		SessionStore = oldStore
	})
	Config.SessionName = "testsession"
	SessionStore = InitSessionStore([]byte("secret-key"))

	otherErr := errors.New("unrelated session failure")
	for _, tc := range []struct {
		name  string
		err   error
		reset bool
	}{
		{name: "direct invalid MAC", err: securecookie.ErrMacInvalid, reset: true},
		{name: "value multi-error", err: securecookie.MultiError{securecookie.ErrMacInvalid}, reset: true},
		{name: "wrapped value multi-error", err: fmt.Errorf("decode cookie: %w", securecookie.MultiError{securecookie.ErrMacInvalid}), reset: true},
		{name: "unrelated error", err: otherErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			w := httptest.NewRecorder()
			session, err := SessionStore.New(req, Config.SessionName)
			if err != nil {
				t.Fatal(err)
			}
			session.Values["example"] = "old"
			got, err := sanitizeSession(w, req, session, tc.err)
			if !tc.reset {
				if got != session || !errors.Is(err, tc.err) {
					t.Fatalf("expected unchanged session and error, got %p, %v", got, err)
				}
				if w.Header().Get("Set-Cookie") != "" {
					t.Fatal("unexpected cookie reset")
				}
				return
			}
			if err != nil || got == nil || got == session || len(got.Values) != 0 {
				t.Fatalf("expected a fresh empty session, got %v, %v", got, err)
			}
			cookies := w.Result().Cookies()
			if len(cookies) != 1 || cookies[0].MaxAge >= 0 {
				t.Fatalf("expected expired session cookie, got %v", cookies)
			}
		})
	}
}
