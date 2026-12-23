package web

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	agenticobs "github.com/ironystock/agentic-obs/v2"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/mcp"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

// Options wires all runtime dependencies into the v2 HTTP server.
type Options struct {
	Config     *config.Config
	ConfigPath string
	Secrets    config.SecretStore
	OBSMgr     *obs.Manager
	DB         *storage.DB
	Automation *automation.Engine
	MCPServer  *mcp.Server
	Logger     *slog.Logger
}

type cachedThumb struct {
	data      []byte
	mimeType  string
	expiresAt time.Time
}

// Server serves the Web Dashboard, REST/SSE APIs, /mcp, Server Card, and /setup.
type Server struct {
	cfg        *config.Config
	configPath string
	secrets    config.SecretStore
	obsMgr     *obs.Manager
	db         *storage.DB
	automation *automation.Engine
	mcpServer  *mcp.Server
	logger     *slog.Logger

	startTime time.Time
	handler   http.Handler

	mu       sync.Mutex
	httpSrv  *http.Server
	listener net.Listener

	thumbMu    sync.RWMutex
	thumbCache map[string]cachedThumb
}

// NewServer constructs a configured HTTP server ready to listen or serve in tests.
func NewServer(opts Options) *Server {
	if opts.Config == nil {
		opts.Config = config.Default()
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Secrets == nil {
		opts.Secrets = config.OSKeyringStore{}
	}

	s := &Server{
		cfg:        opts.Config,
		configPath: opts.ConfigPath,
		secrets:    opts.Secrets,
		obsMgr:     opts.OBSMgr,
		db:         opts.DB,
		automation: opts.Automation,
		mcpServer:  opts.MCPServer,
		logger:     opts.Logger.With("component", "web.server"),
		startTime:  time.Now(),
		thumbCache: make(map[string]cachedThumb),
	}

	mux := http.NewServeMux()
	s.registerRoutes(mux)

	// Layer stdlib Go 1.25+ Cross-Origin Protection (Fetch Metadata + Origin) on state-changing
	// browser requests, optional Bearer auth, and baseline security headers.
	cop := http.NewCrossOriginProtection()
	for _, origin := range s.cfg.Web.AllowedOrigins {
		if err := cop.AddTrustedOrigin(origin); err != nil {
			s.logger.Warn("ignoring invalid allowed_origin", "origin", origin, "error", err)
		}
	}
	// /mcp uses go-sdk's StreamableHTTP localhost DNS-rebinding & Origin check + optional Bearer auth.
	cop.AddInsecureBypassPattern("/mcp")

	s.handler = s.securityHeadersMiddleware(cop.Handler(s.authMiddleware(mux)))
	return s
}

// Handler returns the composed root http.Handler (useful for httptest).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// Start binds the TCP listener and begins serving HTTP in a background goroutine.
func (s *Server) Start(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.httpSrv != nil {
		return nil
	}

	ln, err := net.Listen("tcp", s.cfg.Web.Addr())
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.Web.Addr(), err)
	}

	srv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	s.listener = ln
	s.httpSrv = srv

	go func() {
		s.logger.Info("web server listening", "addr", ln.Addr().String(), "url", "http://"+ln.Addr().String())
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Error("web server terminated unexpectedly", "error", err)
		}
	}()
	return nil
}

// Stop gracefully shuts down the HTTP server.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	s.mu.Unlock()

	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

// Addr returns the bound listener address, or configured address if not started.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.cfg.Web.Addr()
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	// Serve the same embedded artwork as MCP, before the SPA fallback.
	for _, name := range []string{"favicon.svg", "logo.svg"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, agenticobs.BrandFS, "design/"+name)
		})
	}

	// Public health & MCP discovery endpoints
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /.well-known/mcp/server-card.json", s.handleServerCard)

	// MCP 2026-07-28 Streamable HTTP endpoint (handles POST, GET SSE, DELETE)
	if s.mcpServer != nil {
		mcpHandler := s.mcpServer.StreamableHTTPHandler()
		mux.Handle("/mcp", mcpHandler)
	}

	// Secure local URL-elicitation onboarding form (writes credentials directly to OS keyring)
	mux.HandleFunc("GET /setup", s.handleSetupForm)
	mux.HandleFunc("POST /setup", s.handleSetupSubmit)

	// Versioned REST & SSE APIs
	mux.HandleFunc("GET /api/v1/status", s.handleAPIStatus)
	mux.HandleFunc("GET /api/v1/scenes", s.handleAPIScenes)
	mux.HandleFunc("GET /api/v1/scenes/{name}/thumbnail", s.handleAPISceneThumbnail)
	mux.HandleFunc("GET /api/v1/audio", s.handleAPIAudio)
	mux.HandleFunc("GET /api/v1/automation", s.handleAPIAutomation)
	mux.HandleFunc("GET /api/v1/screenshots", s.handleAPIScreenshots)
	mux.HandleFunc("GET /api/v1/history", s.handleAPIHistory)
	mux.HandleFunc("GET /api/v1/docs", s.handleAPIDocsList)
	mux.HandleFunc("GET /api/v1/docs/{name}", s.handleAPIDocHTML)
	mux.HandleFunc("POST /api/v1/actions", s.handleAPIAction)
	mux.HandleFunc("GET /api/v1/events", s.handleAPIEventsSSE)

	// Raw binary screenshot serving
	mux.HandleFunc("GET /screenshot/{name}", s.handleScreenshotImage)

	// Embedded Vite/React SPA fallback
	mux.Handle("/", s.spaHandler())
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !strings.HasPrefix(r.URL.Path, "/apps/") {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := s.cfg.Web.AuthToken
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		// Require Bearer auth on API, MCP, and screenshot routes.
		needsAuth := strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/mcp" ||
			strings.HasPrefix(r.URL.Path, "/screenshot/")
		if !needsAuth {
			next.ServeHTTP(w, r)
			return
		}

		var provided string
		if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
			provided = strings.TrimPrefix(hdr, "Bearer ")
		} else if r.URL.Path == "/api/v1/events" {
			// Browser EventSource cannot attach custom Authorization headers.
			provided = r.URL.Query().Get("token")
		}

		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="agentic-obs"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
