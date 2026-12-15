package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"

	"github.com/clinicmanager/graph"
	"github.com/clinicmanager/graph/generated"
	"github.com/clinicmanager/services/audit/repository"
	gwratelimit "github.com/clinicmanager/services/gateway/middleware"
	tenantmodel "github.com/clinicmanager/services/tenant/graph/model"
	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/clinicmanager/shared/logbuf"
	"github.com/clinicmanager/shared/logger"
	"github.com/clinicmanager/shared/middleware"
)

// newHTTPServer registers every route, then wraps them in middleware.
// Read the wrapping bottom-up: the LAST wrapper listed is the FIRST to run.
//
//	withCORS → recovery → rate limit → auth context → user scope → enriched logging → audit → routes
//
// So a request passes CORS preflight, crash protection, abuse protection,
// login detection (JWT → userId in context and x-user-id header; any
// client-supplied x-user-id is discarded), workspace validation (claimed
// tenant/branch must be one of the user's active assignments), enriched
// logging (ring buffer), then audit logging (async DB), then the handler.
//
// Auth MUST run before audit and logging: both read x-user-id from the
// request header, which withAuthContext sets. Tenant runs last so the
// context is populated with the full four values (tenant/branch/user/app).
func newHTTPServer(cfg Config, services Services, redisClient *redis.Client, auditOutbox *repository.Outbox) *http.Server {
	// In-memory log buffer for the /debug/logs endpoint.
	// Holds ~2000 entries — enough to cover several minutes of traffic.
	ring := logbuf.New(2000)

	mux := http.NewServeMux()

	// Liveness probe. Load balancers and docker healthchecks hit this.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Debug log viewer: reads the last N entries from the ring buffer.
	// Authenticated via JWT (same token as the frontend sends).
	mux.Handle("GET /debug/logs", withAuthContext(
		http.HandlerFunc(middleware.DebugLogsHandler(ring)),
		cfg.JWTSecret,
	))

	// Admin activity log viewer: paginated queries against user_activity_logs.
	// Authenticated via JWT AND restricted to the super_admin app role (checked
	// against the database, never the JWT) — the log spans every tenant.
	mux.Handle("GET /admin/activity", withAuthContext(
		http.HandlerFunc(adminActivityHandler(auditOutbox, ring, services.Users)),
		cfg.JWTSecret,
	))

	// The whole GraphQL API (all domains).
	resolver := graph.NewResolver(
		services.Auth,
		services.Users,
		services.Tenants,
		services.Patients,
		services.Bookings,
		services.Messaging,
		services.Payments,
		services.Templates,
		services.Notifications,
		services.Hr,
		ring,
	)
	graphqlServer := handler.NewDefaultServer(generated.NewExecutableSchema(generated.Config{Resolvers: resolver}))
	mux.Handle("/graphql", graphqlServer)

	// Auth REST endpoints (no login needed — this is HOW you log in).
	mux.Handle("POST /register", registerHandler(services.Auth))
	mux.Handle("POST /login", loginHandler(services.Auth))
	mux.Handle("POST /invite-accept", acceptInviteHandler(services.Auth))
	mux.Handle("GET /verify", verifyHandler(services.Auth))
	mux.Handle("POST /change-password", changePasswordHandler(services.Auth))
	mux.Handle("POST /logout", logoutHandler(services.Auth))
	mux.Handle("POST /logout-all", logoutAllHandler(services.Auth))
	mux.Handle("POST /refresh-token", refreshTokenHandler(services.Auth))
	mux.Handle("POST /forgot-password", forgotPasswordHandler(services.Auth))
	mux.Handle("POST /reset-password", resetPasswordHandler(services.Auth))

	// PayMongo webhooks. PayMongo cannot log in, so this route is public but
	// every delivery is signature-verified inside the payment service before
	// anything is applied.
	mux.HandleFunc("POST /webhooks/paymongo", paymongoWebhookHandler(services.Payments))

	// Realtime chat stream. Browsers hold this connection open and receive
	// one event per new message. EventSource cannot set headers, so the JWT
	// arrives as ?token=… and is verified here; ?userId=… must match the
	// token's identity — streams are never opened for another user.
	mux.HandleFunc("GET /sse/messages", func(w http.ResponseWriter, r *http.Request) {
		sseHandler(w, r, redisClient, cfg.JWTSecret)
	})

	// Realtime notification stream. Same idea as chat: the browser holds the
	// connection open and receives one event per notification for that user.
	mux.HandleFunc("GET /sse/notifications", func(w http.ResponseWriter, r *http.Request) {
		notificationSSEHandler(w, r, redisClient, cfg.JWTSecret)
	})

	// Online presence. Browsers heartbeat here while the app is open; chat
	// surfaces ask who of the people on screen is currently online.
	// Authenticated via JWT (plain fetch with an Authorization header).
	mux.Handle("POST /presence/heartbeat", withAuthContext(
		presenceHeartbeatHandler(redisClient),
		cfg.JWTSecret,
	))
	mux.Handle("GET /presence/online", withAuthContext(
		presenceOnlineHandler(redisClient),
		cfg.JWTSecret,
	))

	// Wrap the entire mux with the Tenant middleware so it reads x-tenant-id,
	// x-branch-id, x-user-id, x-app-id from headers and populates the request
	// context. This MUST come after withAuthContext (which sets x-user-id from
	// the JWT) so the context has all four values set.
	muxHandler := sharedCtx.Tenant(mux)

	// Chain (outermost → innermost):
	//   CORS → Recovery → RateLimiter → AuthContext → UserScope → EnrichedLogging → Audit → Tenant → mux
	// Audit and logging read x-user-id from the header, so both must execute
	// AFTER withAuthContext — meaning withAuthContext must WRAP them, not
	// be wrapped by them. UserScope runs right after auth so the verified
	// user ID is available while the tenant/branch headers are still raw.
	var app http.Handler = muxHandler
	app = middleware.AuditMiddleware(auditOutbox, ring)(app)
	app = middleware.EnrichedLoggingMiddleware(ring)(app)
	app = withUserScope(app, services.Tenants.GetAssignmentsByUser, func(ctx context.Context, userID string) bool {
		return services.Users.RequireSuperAdmin(ctx) == nil
	})
	app = withAuthContext(app, cfg.JWTSecret)
	app = gwratelimit.NewRateLimiter(100, time.Minute).Limit(app)
	app = middleware.RecoveryMiddleware(app)
	app = withCORS(app)

	// SSE handlers clear the write deadline so their long-lived streams can stay open.
	return &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      app,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

// runUntilShutdown serves requests, then waits for Ctrl+C (or SIGTERM from
// Docker) and gives in-flight requests a moment to finish before exiting.
func runUntilShutdown(server *http.Server, port string) {
	go func() {
		logger.Info(context.Background(), "monolith listening", "port", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error(context.Background(), "server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	<-quit

	logger.Info(context.Background(), "shutting down, finishing in-flight requests")
	if err := server.Shutdown(context.Background()); err != nil {
		logger.Error(context.Background(), "graceful shutdown failed", "error", err)
	}
}

// authClaims is the shape of OUR login tokens: just a user ID plus the
// standard expiry/issued-at fields. Created in the auth service, read here.
type authClaims struct {
	UserID string `json:"userId"`
	jwt.RegisteredClaims
}

// validateToken parses the "Authorization: Bearer <token>" header.
// It returns nil when the header is missing or the token is invalid —
// GraphQL stays open to anonymous callers and each resolver decides whether
// it needs a logged-in user.
func validateToken(r *http.Request, secret string) *authClaims {
	header := r.Header.Get("Authorization")
	tokenString := strings.TrimPrefix(header, "Bearer ")
	if tokenString == header {
		return nil // header missing, or not a Bearer token
	}
	return parseClaims(tokenString, secret)
}

// parseClaims verifies a signed JWT string and returns its claims, or nil
// when the token is missing, malformed, or signed with the wrong key.
func parseClaims(tokenString, secret string) *authClaims {
	if tokenString == "" {
		return nil
	}
	token, err := jwt.ParseWithClaims(tokenString, &authClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil
	}
	claims, ok := token.Claims.(*authClaims)
	if !ok || !token.Valid {
		return nil
	}
	return claims
}

// withAuthContext detects a logged-in user (when a valid token is present)
// and stores their ID in the request context, where services read it back
// via context.UserIDFromCtx. No token = anonymous request, which is fine
// for public routes like /login and /verify.
//
// The client-supplied x-user-id header is ALWAYS discarded first: identity
// comes only from a verified JWT. Without this strip, an anonymous caller
// could set "x-user-id: <victim>" and every resolver downstream (which
// trusts the header via the Tenant middleware) would act as the victim —
// including overwriting their E2EE public key.
func withAuthContext(next http.Handler, secret string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("x-user-id")
		if claims := validateToken(r, secret); claims != nil && claims.UserID != "" {
			r.Header.Set("x-user-id", claims.UserID)
			r = r.WithContext(sharedCtx.SetUserID(r.Context(), claims.UserID))
		}
		next.ServeHTTP(w, r)
	})
}

// withUserScope validates the caller's claimed x-tenant-id / x-branch-id
// headers against their ACTIVE tenant assignments. A logged-in user may only
// operate inside a tenant/branch they are actually assigned to; claiming any
// other pair is refused with 403 instead of being trusted for DB scoping.
//
// Runs AFTER withAuthContext (needs the verified user ID) and BEFORE the
// Tenant middleware (which copies these headers into the request context).
// Requests without tenant/branch headers pass through untouched — public
// routes are unaffected, and tenant-requiring resolvers already reject an
// empty tenant themselves.
//
// Platform admins are the one exception: the superadmin UI deliberately acts
// on branches the admin is NOT assigned to, so when no assignment matches we
// fall through to isSuperAdmin and let genuine super_admins through. The
// role check is only paid for on a mismatch — normal users whose tenant
// matches never trigger it.
func withUserScope(
	next http.Handler,
	assignments func(ctx context.Context, userID string) ([]*tenantmodel.TenantUserAssignment, error),
	isSuperAdmin func(ctx context.Context, userID string) bool,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := sharedCtx.UserIDFromCtx(r.Context())
		tenantID := r.Header.Get("x-tenant-id")
		branchID := r.Header.Get("x-branch-id")
		if userID == "" || (tenantID == "" && branchID == "") {
			next.ServeHTTP(w, r)
			return
		}

		list, err := assignments(r.Context(), userID)
		if err != nil {
			logger.Error(r.Context(), "scope validation: assignment lookup failed", "error", err.Error())
			http.Error(w, `{"errors":[{"message":"could not validate your workspace access"}]}`, http.StatusInternalServerError)
			return
		}

		for _, a := range list {
			if !a.IsActive || a.Tenant == nil || a.Branch == nil {
				continue
			}
			tenantOK := tenantID == "" || a.Tenant.ID == tenantID
			branchOK := branchID == "" || a.Branch.ID == branchID
			if tenantOK && branchOK {
				next.ServeHTTP(w, r)
				return
			}
		}

		// No assignment matches the claimed workspace. Allow it only for a
		// genuine super_admin (checked against the database, never the JWT).
		if isSuperAdmin(r.Context(), userID) {
			next.ServeHTTP(w, r)
			return
		}

		http.Error(w, `{"errors":[{"message":"you are not assigned to this workspace"}]}`, http.StatusForbidden)
	})
}

// withCORS answers browser preflight (OPTIONS) requests and stamps every
// response with the headers browsers require for cross-origin calls from
// the frontend. The frontend origin is echoed back; credentials are allowed
// because the UI sends the Authorization header.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, x-tenant-id, x-branch-id, x-user-id, x-app-id, apollo-require-preflight, x-apollo-operation-name")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Max-Age", "86400")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}
