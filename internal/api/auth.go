package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// sessionCookie is the name of the cookie that carries a session.
const sessionCookie = "sorraa_session"

// SignIn is the port to the account use cases.
type SignIn interface {
	Exists(ctx context.Context) (bool, error)
	Setup(ctx context.Context, username, password string) (app.Session, error)
	Login(ctx context.Context, username, password string) (app.Session, error)
	Logout(ctx context.Context, token string) error
	Authenticate(ctx context.Context, token string) (bool, error)
}

// caller is what the guard learned about who made a call.
type caller struct {
	// local is true for a call from the machine itself.
	local bool
	// secure is true for a call that came over TLS.
	secure bool
	// session is the token of the session cookie, if there is one.
	session string
	// keyPresented is true for a call that carries an API key; keyValid when
	// sorraa knows it, and keyName is then the name of the key.
	keyPresented bool
	keyValid     bool
	keyName      string
}

type callerKey struct{}

func callerOf(ctx context.Context) caller {
	who, _ := ctx.Value(callerKey{}).(caller)

	return who
}

func (s *server) GetAuthStatus(ctx context.Context, _ apigen.GetAuthStatusRequestObject) (apigen.GetAuthStatusResponseObject, error) {
	who := callerOf(ctx)
	enforced, err := s.APIKeys.Enforced(ctx)
	if err != nil {
		return nil, err
	}
	exists, err := s.Accounts.Exists(ctx)
	if err != nil {
		return nil, err
	}
	signedIn, err := s.Accounts.Authenticate(ctx, who.session)
	if err != nil {
		return nil, err
	}

	return apigen.GetAuthStatus200JSONResponse{Required: enforced && !who.local, AccountExists: exists, SignedIn: signedIn}, nil
}

func (s *server) SetupAccount(ctx context.Context, request apigen.SetupAccountRequestObject) (apigen.SetupAccountResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	session, err := s.Accounts.Setup(ctx, request.Body.Username, request.Body.Password)
	if err != nil {
		return nil, err
	}
	cookie := sessionCookieFor(callerOf(ctx), session.Token, session.ExpiresAt)

	return apigen.SetupAccount204Response{Headers: apigen.SetupAccount204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) Login(ctx context.Context, request apigen.LoginRequestObject) (apigen.LoginResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	session, err := s.Accounts.Login(ctx, request.Body.Username, request.Body.Password)
	if err != nil {
		return nil, err
	}
	cookie := sessionCookieFor(callerOf(ctx), session.Token, session.ExpiresAt)

	return apigen.Login204Response{Headers: apigen.Login204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) Logout(ctx context.Context, _ apigen.LogoutRequestObject) (apigen.LogoutResponseObject, error) {
	who := callerOf(ctx)
	if err := s.Accounts.Logout(ctx, who.session); err != nil {
		return nil, err
	}
	cookie := sessionCookieFor(who, "", time.Unix(0, 0))

	return apigen.Logout204Response{Headers: apigen.Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}

// sessionCookieFor is the Set-Cookie value that carries a session, or, for
// an empty token, empties the cookie.
func sessionCookieFor(who caller, token string, expires time.Time) string {
	// Secure follows the transport: an install on plain HTTP has to sign in too.
	cookie := http.Cookie{ //nolint:gosec // see above
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   who.secure,
		SameSite: http.SameSiteStrictMode,
	}
	if token == "" {
		cookie.MaxAge = -1
	}

	return cookie.String()
}
