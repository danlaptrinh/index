package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/config"
	"homeproxy-reseller/internal/db"
	"homeproxy-reseller/internal/googleindex"
	"homeproxy-reseller/internal/handlers"
	"homeproxy-reseller/internal/homeproxy"
	"homeproxy-reseller/internal/indexnow"
	"homeproxy-reseller/internal/instantindexer"
	"homeproxy-reseller/internal/oneindexer"
	"homeproxy-reseller/internal/urlcheck"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer pool.Close()

	hpClient := homeproxy.NewClient(
		cfg.BaseURL,
		cfg.APIToken,
		cfg.MerchantID,
		cfg.MarkupPercent,
		cfg.OrderMode,
		cfg.StaticOrderPath,
		cfg.RotateOrderPath,
	)

	oiClient := oneindexer.NewClient(
		cfg.OneIndexerBaseURL,
		cfg.OneIndexerEmail,
		cfg.OneIndexerPassword,
	)
	loadCtx, loadCancel := context.WithTimeout(context.Background(), 5*time.Second)
	handlers.LoadSavedIndexerCredentials(loadCtx, pool, cfg.JWTSecret, oiClient)
	loadCancel()

	iiClient := instantindexer.NewClient(
		cfg.InstantIndexerBaseURL,
		cfg.InstantIndexerAPIKey,
	)
	inClient := indexnow.NewClient()
	urlChecker := urlcheck.NewChecker()
	googleClient := googleindex.NewClient()

	healthH := handlers.NewHealthHandler(pool, cfg.OrderMode)
	authH := handlers.NewAuthHandler(pool, cfg, hpClient)
	productsH := handlers.NewProductsHandler(hpClient)
	ordersH := handlers.NewOrdersHandler(pool, cfg, hpClient)
	walletH := handlers.NewWalletHandler(pool, cfg, hpClient)
	rotateH := handlers.NewRotateHandler(hpClient)
	indexerH := handlers.NewIndexerHandler(pool, oiClient, cfg)
	instantH := handlers.NewInstantIndexerHandler(pool, iiClient)
	indexNowH := handlers.NewIndexNowHandler(pool, inClient)
	toolsH := handlers.NewToolsHandler(urlChecker)
	googleH := handlers.NewGoogleIndexHandler(pool, cfg, googleClient)
	queueH := handlers.NewQueueHandler(pool, googleH, iiClient, inClient)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	queueH.StartWorker(workerCtx)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware(cfg.CORSOrigin))

	requireAuth := auth.RequireAuth(cfg.JWTSecret, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Bạn cần đăng nhập để thực hiện thao tác này"}`))
	})

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", healthH.Check)

		api.Post("/auth/register", authH.Register)
		api.Post("/auth/login", authH.Login)
		api.Post("/auth/logout", authH.Logout)
		api.With(requireAuth).Get("/auth/me", authH.Me)

		api.Get("/products", productsH.List)
		api.Get("/proxy/rotate", rotateH.Rotate)

		api.Group(func(protected chi.Router) {
			protected.Use(requireAuth)
			protected.Get("/homeproxy/account", walletH.HomeProxyAccount)
			protected.Post("/orders", ordersH.Create)
			protected.Get("/orders", ordersH.List)
			protected.Get("/wallet/transactions", walletH.ListTransactions)
			protected.Post("/wallet/deposit-intent", walletH.DepositIntent)
			protected.Post("/wallet/sandbox-topup", walletH.SandboxTopup)

			protected.Get("/indexer/status", indexerH.Status)
			protected.Post("/indexer/connect", indexerH.Connect)
			protected.Post("/indexer/disconnect", indexerH.Disconnect)
			protected.Get("/indexer/campaigns", indexerH.ListCampaigns)
			protected.Post("/indexer/campaigns", indexerH.CreateCampaign)
			protected.Get("/indexer/campaigns/{id}", indexerH.GetCampaign)
			protected.Delete("/indexer/campaigns/{id}", indexerH.DeleteCampaign)

			protected.Get("/instant-indexer/balance", instantH.Balance)
			protected.Get("/instant-indexer/history", instantH.History)
			protected.Post("/instant-indexer/submit", instantH.Submit)

			protected.Get("/indexnow/sites", indexNowH.ListSites)
			protected.Post("/indexnow/sites", indexNowH.SaveSite)
			protected.Delete("/indexnow/sites/{id}", indexNowH.DeleteSite)
			protected.Post("/indexnow/verify-key", indexNowH.VerifyKey)
			protected.Post("/indexnow/submit", indexNowH.Submit)
			protected.Get("/indexnow/history", indexNowH.History)

			protected.Post("/tools/precheck", toolsH.Precheck)
			protected.Post("/tools/parse-sitemap", toolsH.ParseSitemap)
			protected.Post("/tools/generate-hub", toolsH.GenerateHub)

			protected.Get("/google-index/accounts", googleH.ListAccounts)
			protected.Post("/google-index/accounts", googleH.AddAccount)
			protected.Delete("/google-index/accounts/{id}", googleH.DeleteAccount)
			protected.Post("/google-index/publish", googleH.PublishBatch)
			protected.Get("/google-index/logs", googleH.ListLogs)

			protected.Post("/queue/enqueue", queueH.Enqueue)
			protected.Get("/queue/jobs", queueH.ListJobs)
			protected.Post("/queue/retry-failed", queueH.RetryFailed)
			protected.Delete("/queue/jobs/completed", queueH.ClearCompleted)
		})
	})

	r.NotFound(handlers.NewSPAHandler(cfg.StaticDir).ServeHTTP)

	srv := &http.Server{
		Addr:              cfg.Host + ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("HomeProxy Reseller server listening on http://%s:%s (orderMode=%s)", cfg.Host, cfg.Port, cfg.OrderMode)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	stop, stopCancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopCancel()
	<-stop.Done()
	workerCancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}

func corsMiddleware(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqOrigin := r.Header.Get("Origin")
			if reqOrigin != "" && reqOrigin == origin {
				w.Header().Set("Access-Control-Allow-Origin", reqOrigin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
