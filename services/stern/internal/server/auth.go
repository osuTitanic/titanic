package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/osuTitanic/titanic/internal/authentication"
)

func (ctx *Context) IsAuthenticated() bool {
	return ctx != nil && ctx.CurrentUser != nil
}

func (ctx *Context) ResolveAuthentication() {
	cookie, err := ctx.Request.Cookie(authentication.WebsiteSessionCookieName)
	if err != nil {
		return
	}

	session, err := ctx.State.SessionStore.Validate(ctx.Context(), cookie.Value, time.Now())
	if err != nil {
		ctx.Logger.Warn("Failed to validate website session", "error", err)
		ctx.ExpireSessionCookie()
		return
	}
	if session == nil {
		ctx.ExpireSessionCookie()
		return
	}

	user, err := ctx.State.Users.ById(session.UserId)
	if err != nil {
		ctx.Logger.Warn("Failed to load authenticated user", "user_id", session.UserId, "error", err)
		return
	}
	if user == nil {
		ctx.ExpireSessionCookie()
		return
	}
	if !user.Activated {
		ctx.ExpireSessionCookie()
		return
	}

	ctx.CurrentSession = session
	ctx.CurrentUser = user
	ctx.CSRFToken, err = ctx.EnsureCSRFToken()
	if err != nil {
		ctx.Logger.Warn("Failed to load csrf token", "user_id", user.Id, "error", err)
	}
}

func (ctx *Context) EnsureCSRFToken() (string, error) {
	if !ctx.IsAuthenticated() {
		return "", nil
	}

	token, err := ctx.State.CSRFStore.Get(ctx.Context(), ctx.CurrentUser.Id)
	if err != nil {
		return "", err
	}
	if token != "" {
		return token, nil
	}

	return ctx.State.CSRFStore.Upsert(ctx.Context(), ctx.CurrentUser.Id)
}

func (ctx *Context) RefreshCSRFToken() (string, error) {
	if !ctx.IsAuthenticated() {
		return "", nil
	}

	token, err := ctx.State.CSRFStore.Upsert(ctx.Context(), ctx.CurrentUser.Id)
	if err != nil {
		return "", err
	}

	ctx.CSRFToken = token
	return token, nil
}

func (ctx *Context) ValidateCSRF() (bool, error) {
	if !ctx.IsAuthenticated() {
		return false, nil
	}

	token := strings.TrimSpace(ctx.Request.Header.Get("X-CSRF-Token"))
	if token == "" {
		token = strings.TrimSpace(ctx.Request.FormValue("csrf_token"))
	}

	return ctx.State.CSRFStore.Validate(ctx.Context(), ctx.CurrentUser.Id, token)
}

func (ctx *Context) ExpireSessionCookie() {
	http.SetCookie(
		ctx.Response,
		authentication.NewExpiredWebsiteSessionCookie(ctx.State.Config, ctx.Request),
	)
}

func (ctx *Context) DeleteCurrentSessionCookie() error {
	if ctx.CurrentSession != nil {
		return ctx.State.SessionStore.Delete(ctx.Context(), ctx.CurrentSession.UserId, ctx.CurrentSession.Id)
	}

	// Check if we have a cookie still present from the old way of storing tokens
	cookie, err := ctx.Request.Cookie(authentication.WebsiteSessionCookieName)
	if err != nil {
		return nil
	}
	if cookie.Value == "" {
		return nil
	}
	// TODO: Perhaps we could convert this into a new website session?
	return ctx.State.SessionStore.DeleteToken(ctx.Context(), cookie.Value)
}

func (ctx *Context) DeleteCurrentCSRFToken() error {
	if !ctx.IsAuthenticated() {
		return nil
	}

	return ctx.State.CSRFStore.Delete(ctx.Context(), ctx.CurrentUser.Id)
}
