// Package server assembles accountd's HTTP surface: an API/OIDC side and a
// reverse-proxied frontend side, behind one listener (the single front door).
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/flash"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/google"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/handler"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/issuer"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/mailer"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/oidc"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/session"
)

// Deps are the infrastructure handles the router needs.
type Deps struct {
	FrontendURL  string
	Pool         *pgxpool.Pool
	RDB          *redis.Client
	Secure       bool
	Issuer       string
	IssuerHosts  issuer.Hosts
	KeyEncHex    string
	GlobalSecret string
	SMTP         mailer.Config
	Google       google.Config
	// GoogleProvider overrides the upstream client (tests inject a fake).
	// When nil, a real Google client is built from Google.
	GoogleProvider    google.Provider
	Log               *slog.Logger
	RateLimitsEnabled bool
	// Deletion, when supplied, shares the purge worker's service instance.
	// DeleteGrace is used to build one when Deletion is nil (e.g. tests).
	Deletion    *service.Deletion
	DeleteGrace time.Duration
}

// New builds the root handler. FrontendURL may be empty, in which case
// non-API routes return 404 (API-only mode).
func New(d Deps) (http.Handler, error) {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger(d.Log))
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			iss := issuer.ResolveWithHosts(r, d.Issuer, d.IssuerHosts)
			next.ServeHTTP(w, r.WithContext(issuer.WithIssuer(r.Context(), iss)))
		})
	})
	r.Use(middleware.Timeout(30 * time.Second))

	// --- domain wiring -------------------------------------------------------
	accounts := repository.NewAccount(d.Pool)
	personaRepo := repository.NewPersona(d.Pool)
	recoveryRepo := repository.NewRecoveryCode(d.Pool)
	claimRepo := repository.NewIdentityClaim(d.Pool)
	authRepo := repository.NewAuthMethod(d.Pool)
	notifyRepo := repository.NewNotification(d.Pool)
	orgRepo := repository.NewOrganization(d.Pool)
	clientRepo := repository.NewClient(d.Pool)
	svc := service.NewAccount(accounts, personaRepo, recoveryRepo, claimRepo, notifyRepo)
	googleSvc := service.NewGoogle(accounts, authRepo, claimRepo, recoveryRepo)
	orgSvc := service.NewOrganizationService(orgRepo, accounts, clientRepo)
	sessions := session.New(d.RDB, d.Secure)
	mail := mailer.New(d.SMTP, d.Log)

	upstream := d.GoogleProvider
	if upstream == nil {
		upstream = google.New(d.Google)
	}
	authH := handler.NewAuth(svc, sessions, d.Log)
	googleH := handler.NewGoogle(upstream, googleSvc, sessions, flash.New(d.RDB, 30*time.Minute), d.Secure, d.Log)
	personaH := handler.NewPersona(svc, sessions, d.Log)
	identityH := handler.NewIdentity(svc, sessions, mail, d.Log)
	notifyH := handler.NewNotify(notifyRepo, sessions, d.Log)
	orgH := handler.NewOrganization(orgSvc, sessions, d.Issuer, d.IssuerHosts, d.Log)
	limiter := handler.NewRateLimiter(d.RDB, d.RateLimitsEnabled)

	// --- OIDC provider -------------------------------------------------------
	store := oidc.NewStorage(d.Pool)
	deletionSvc := d.Deletion
	if deletionSvc == nil {
		deletionSvc = service.NewDeletion(accounts, d.DeleteGrace)
	}
	deletionH := handler.NewDeletion(deletionSvc, sessions, store.RevokeAllForAccount, d.Log)

	keys, err := oidc.NewKeyService(d.Pool, d.KeyEncHex)
	if err != nil {
		return nil, err
	}
	if _, err := keys.EnsureActiveKey(context.Background()); err != nil {
		return nil, fmt.Errorf("oidc key bootstrap: %w", err)
	}
	provider, err := oidc.NewProvider(d.Pool, keys, d.Issuer, []byte(d.GlobalSecret))
	if err != nil {
		return nil, err
	}
	oidcH := handler.NewOIDC(provider, keys, personaRepo, clientRepo, sessions, svc,
		oidc.NewPersonaDefault(d.Pool), d.Issuer, d.IssuerHosts, d.Log)

	// --- health --------------------------------------------------------------
	r.Get("/healthz", handler.Healthz)

	// --- OIDC (standards endpoints — products depend on these paths) --------
	r.Get("/.well-known/openid-configuration", oidcH.Discovery)
	r.Get("/.well-known/jwks.json", oidcH.JWKS)
	r.Get("/jwks.json", oidcH.JWKS)
	r.Get("/authorize", oidcH.Authorize)
	r.With(limiter.Protect("token", 60, time.Minute)).Post("/token", oidcH.Token)
	r.Get("/userinfo", oidcH.UserInfo)
	r.Post("/revoke", oidcH.Revoke)

	// --- API -----------------------------------------------------------------
	r.Route("/api", func(api chi.Router) {
		api.With(limiter.Protect("register", 5, time.Hour)).Post("/auth/register", authH.Register)
		api.With(limiter.Protect("login", 10, 15*time.Minute)).Post("/auth/login", authH.Login)
		api.Post("/auth/logout", authH.Logout)
		api.With(limiter.Protect("forgot", 10, time.Hour)).Post("/auth/forgot-password", authH.ForgotPassword)
		api.With(limiter.Protect("reset", 10, time.Hour)).Post("/auth/reset-password", authH.ResetPassword)

		// --- Google sign-in (Account as an upstream OIDC client) -------------
		api.Get("/auth/google/status", googleH.Status)
		api.With(limiter.Protect("google-start", 10, time.Hour)).Get("/auth/google/start", googleH.Start)
		api.With(limiter.Protect("google-callback", 20, time.Hour)).Get("/auth/google/callback", googleH.Callback)

		api.Get("/me", authH.Me)
		api.Get("/me/identities", authH.Identities)
		api.Post("/me/identities", identityH.Add)
		api.Delete("/me/identities/{id}", identityH.Delete)
		api.With(limiter.Protect("identity-otp", 10, time.Hour)).Post("/me/identities/{id}/verify", identityH.RequestByID)
		api.Post("/me/identities/{id}/confirm", identityH.ConfirmByID)
		api.Get("/me/auth-methods", googleH.Methods)
		api.Patch("/me", authH.ChangeUsername)
		api.With(limiter.Protect("password", 10, time.Hour)).Post("/me/password", authH.ChangePassword)
		api.Post("/me/recovery-codes", authH.RegenerateRecoveryCodes)
		api.Get("/me/recovery-codes/initial", googleH.PendingRecoveryCodes)
		api.With(limiter.Protect("account-delete", 5, time.Hour)).Delete("/me", deletionH.DeleteAccount)

		api.Get("/personas", personaH.List)
		api.Post("/personas", personaH.Create)
		api.Patch("/personas/{id}", personaH.Update)
		api.Delete("/personas/{id}", personaH.Delete)

		api.Get("/notifications", notifyH.List)
		// Static path before {id}/read so "unread-count" isn't parsed as a UUID.
		api.Get("/notifications/unread-count", notifyH.UnreadCount)
		api.Post("/notifications/{id}/read", notifyH.MarkRead)
		api.Post("/notifications/read-all", notifyH.MarkAllRead)

		api.Post("/oidc/persona-select", oidcH.PersonaSelect)

		// --- Organizations ---------------------------------------------------
		api.Get("/organizations", orgH.ListOrgs)
		api.Post("/organizations", orgH.CreateOrg)
		api.Route("/organizations/{id}", func(org chi.Router) {
			org.Get("/", orgH.GetOrg)
			org.Patch("/", orgH.UpdateOrg)
			org.Get("/members", orgH.ListMembers)
			org.Post("/members", orgH.AddMember)
			org.Route("/members/{accountId}", func(m chi.Router) {
				m.Patch("/", orgH.UpdateMember)
				m.Delete("/", orgH.RemoveMember)
			})
			org.Get("/apps", orgH.ListApps)
			org.Post("/apps", orgH.CreateApp)
			org.Route("/apps/{clientId}", func(a chi.Router) {
				a.Get("/", orgH.GetApp)
				a.Patch("/", orgH.UpdateApp)
				a.Delete("/", orgH.DeleteApp)
				a.Post("/secret", orgH.RegenerateSecret)
			})
			org.Post("/apps/assign", orgH.AssignClient)
			org.Get("/oidc", orgH.OIDCInfo)
		})
	})

	// --- Frontend (everything else) ----------------------------------------
	if d.FrontendURL != "" {
		proxy, err := newFrontendProxy(d.FrontendURL, d.Secure)
		if err != nil {
			return nil, err
		}
		r.Handle("/*", proxy)
	} else {
		r.NotFound(func(w http.ResponseWriter, req *http.Request) {
			http.NotFound(w, req)
		})
	}
	return r, nil
}

// newFrontendProxy reverse-proxies non-API routes to the SvelteKit server
// (Vite dev server in dev, built Node server in prod).
func newFrontendProxy(target string, secure bool) (http.Handler, error) {
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	p := httputil.NewSingleHostReverseProxy(u)
	original := p.Director
	p.Director = func(r *http.Request) {
		// Keep the browser-facing origin: Host is rewritten to the
		// loopback target, but the app behind us (SvelteKit) derives its
		// self-origin — CSRF checks and absolute URLs — from the
		// X-Forwarded-* headers. Proto follows the cookie scheme
		// (COOKIE_SECURE): the public front door terminates TLS.
		fwdHost := r.Host
		original(r)
		r.Header.Set("X-Forwarded-Host", fwdHost)
		if secure {
			r.Header.Set("X-Forwarded-Proto", "https")
		} else {
			r.Header.Set("X-Forwarded-Proto", "http")
		}
		r.Host = u.Host
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// WebSocket upgrades must outlive middleware.Timeout's 30s
		// deadline: reverseproxy tears the socket down when the request
		// context is done (handleUpgradeResponse selects on ctx.Done()).
		// With the deadline attached, Vite's HMR socket died every 30s in
		// dev and its reconnect did a full page reload, wiping in-memory
		// page state (e.g. the recovery codes shown once at registration).
		// Detach cancellation only — values (request ID, etc.) survive.
		if r.Header.Get("Upgrade") != "" {
			r = r.WithContext(context.WithoutCancel(r.Context()))
		}
		p.ServeHTTP(w, r)
	}), nil
}

func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Info("http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
			)
		})
	}
}
