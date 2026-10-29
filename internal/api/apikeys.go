package api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/core"
)

// KeyRing is the port to the API key use cases.
type KeyRing interface {
	Create(ctx context.Context, name string) (core.APIKey, string, error)
	List(ctx context.Context) ([]core.APIKey, error)
	Revoke(ctx context.Context, id int64) error
	Identify(ctx context.Context, token string) (core.APIKey, bool, error)
	Enforced(ctx context.Context) (bool, error)
	SetEnforced(ctx context.Context, enforced bool) error
}

func (s *server) ListAPIKeys(ctx context.Context, _ apigen.ListAPIKeysRequestObject) (apigen.ListAPIKeysResponseObject, error) {
	keys, err := s.APIKeys.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListAPIKeys200JSONResponse{Items: make([]apigen.ApiKey, 0, len(keys))}
	for _, key := range keys {
		response.Items = append(response.Items, toAPIKey(key))
	}

	return response, nil
}

func (s *server) CreateAPIKey(ctx context.Context, request apigen.CreateAPIKeyRequestObject) (apigen.CreateAPIKeyResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	key, token, err := s.APIKeys.Create(ctx, request.Body.Name)
	if err != nil {
		return nil, err
	}

	return apigen.CreateAPIKey201JSONResponse{ApiKey: toAPIKey(key), Key: token}, nil
}

func (s *server) RevokeAPIKey(ctx context.Context, request apigen.RevokeAPIKeyRequestObject) (apigen.RevokeAPIKeyResponseObject, error) {
	if err := s.APIKeys.Revoke(ctx, request.ApiKeyId); err != nil {
		return nil, err
	}

	return apigen.RevokeAPIKey204Response{}, nil
}

func (s *server) GetAPIAccess(ctx context.Context, _ apigen.GetAPIAccessRequestObject) (apigen.GetAPIAccessResponseObject, error) {
	enforced, err := s.APIKeys.Enforced(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetAPIAccess200JSONResponse{Required: enforced}, nil
}

func (s *server) SetAPIAccess(ctx context.Context, request apigen.SetAPIAccessRequestObject) (apigen.SetAPIAccessResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	if err := s.APIKeys.SetEnforced(ctx, request.Body.Required); err != nil {
		return nil, err
	}

	return apigen.SetAPIAccess200JSONResponse{Required: request.Body.Required}, nil
}

// toAPIKey never carries the key, which is not kept.
func toAPIKey(key core.APIKey) apigen.ApiKey {
	out := apigen.ApiKey{Id: key.ID, Name: key.Name, Prefix: key.Prefix, CreatedAt: key.CreatedAt}
	if !key.LastUsedAt.IsZero() {
		lastUsed := key.LastUsedAt
		out.LastUsedAt = &lastUsed
	}

	return out
}

// guard refuses a call from beyond the local machine that carries neither a
// valid session nor a valid API key, while one is required (ADR 0023, 0024).
// A call from the machine itself always passes, and so do the health check
// and the calls that sign in. It tells the handlers who called.
func guard(keys KeyRing, accounts SignIn, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := caller{local: fromThisMachine(r), secure: r.TLS != nil}
		if cookie, err := r.Cookie(sessionCookie); err == nil {
			who.session = cookie.Value
		}
		// A key that is presented is looked at whatever the access rule, so
		// that the system call can tell a wrong key from a good one.
		if token := presentedKey(r); token != "" {
			key, valid, err := keys.Identify(r.Context(), token)
			if err != nil {
				writeProblem(logger, w, r, err)

				return
			}
			who.keyPresented, who.keyValid, who.keyName = true, valid, key.Name
		}
		ctx := context.WithValue(r.Context(), callerKey{}, who)
		r = r.WithContext(ctx)

		if who.local || isOpenPath(r.URL.Path) {
			next.ServeHTTP(w, r)

			return
		}
		enforced, err := keys.Enforced(ctx)
		if err != nil {
			writeProblem(logger, w, r, err)

			return
		}
		if !enforced {
			next.ServeHTTP(w, r)

			return
		}

		signedIn, err := accounts.Authenticate(ctx, who.session)
		if err != nil {
			writeProblem(logger, w, r, err)

			return
		}
		if !signedIn && !who.keyValid {
			w.Header().Set("WWW-Authenticate", `Bearer realm="sorraa"`)
			writeProblem(logger, w, r, core.ErrUnauthorized)

			return
		}
		next.ServeHTTP(w, r)
	})
}

// isOpenPath tells the calls that need neither a session nor a key: the
// health check and the ones that sign in.
func isOpenPath(path string) bool {
	switch strings.TrimPrefix(path, BasePath) {
	case "/health", "/auth/status", "/auth/setup", "/auth/login", "/auth/logout":
		return true
	}

	return false
}

// presentedKey is the key a call carries: a bearer token or X-Api-Key.
func presentedKey(r *http.Request) string {
	if value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(value)
	}

	return strings.TrimSpace(r.Header.Get("X-Api-Key"))
}

// fromThisMachine reports whether a call comes from the loopback address.
func fromThisMachine(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}
