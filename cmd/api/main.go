package main

import (
	"bizMate/internal/api/activity"
	"bizMate/internal/api/agents"
	"bizMate/internal/api/auth"
	"bizMate/internal/api/calendar"
	"bizMate/internal/api/dashboard"
	"bizMate/internal/api/export"
	"bizMate/internal/api/forms"
	mcpapi "bizMate/internal/api/mcp"
	notificationsapi "bizMate/internal/api/notifications"
	oauthapi "bizMate/internal/api/oauth"
	"bizMate/internal/api/permissions"
	"bizMate/internal/api/projects"
	"bizMate/internal/api/tasks"
	"bizMate/internal/api/workflows"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	agentdomain "bizMate/internal/domain/agents"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/mailer"
	"bizMate/internal/platform/storage"
	notificationservice "bizMate/internal/services/notifications"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func init() {
	isTestEnvironment := strings.HasSuffix(os.Args[0], ".test")
	if isTestEnvironment {
		return
	}

	env.SetupEnv("cmd/api/.env.local")
	env.ValidateAPIEnv()
}

func main() {
	rateLimitMax := env.RateLimitMax()
	mongoDB, err := dbx.GetMongoDB()
	if err != nil {
		log.Fatal(err)
	}
	if err := mongostore.CreateMongoCollectionIndices(context.Background(), mongoDB); err != nil {
		log.Fatal("create MongoDB indexes: ", err)
	}
	if err := mongostore.EnsureActivityTTL(context.Background(), mongoDB, env.Env.RetentionEnabled); err != nil {
		log.Fatal("configure activity retention: ", err)
	}

	jobs.InitLogsLocalPubSub()
	mailer.StartOutboxWorker()
	notificationservice.StartEmailDigestWorker()
	notificationservice.StartTaskReminderWorker()
	calendar.StartCalendarReminderWorker()
	storage.StartCleanupWorker()
	workflowCtx, stopWorkflow := context.WithCancel(context.Background())
	defer stopWorkflow()

	// SSE listeners across API instances wake up from Postgres NOTIFY
	if pgConn, err := dbx.GetPostgresDB(); err == nil {
		agentdomain.ListenForRunNotifications(workflowCtx, pgConn)
	} else {
		log.Println("agent run notifications disabled:", err)
	}
	if env.Env.WorkflowQueueEnabled {
		if env.Env.WorkflowJobsQueueUrl == "" {
			log.Fatal("WORKFLOW_JOBS_QUEUE_URL must be set when WORKFLOW_QUEUE_ENABLED=true")
		}
		sqsClient, err := storage.GetSqsClient()
		if err != nil {
			log.Fatal(err)
		}
		// the worker owns execution and the scheduler; this process only enqueues, so no run executes twice
		workflow.SetQueue(jobs.NewSQSQueue(sqsClient, env.Env.WorkflowJobsQueueUrl))
	} else {
		pgConn, err := dbx.GetPostgresDB()
		if err != nil {
			log.Fatal(err)
		}
		go workflow.StartScheduler(workflowCtx, repository.New(pgConn))
	}

	// AGENTS_ENABLED is the global kill switch: without it no agent routes, scheduler or queue are wired at all.
	if env.Env.AgentsEnabled {
		// without a queue the API executes agent runs inline (single-process dev) and therefore also owns the scheduler
		if !env.Env.AgentQueueEnabled {
			agentdomain.StartScheduler(workflowCtx, nil)
			agentdomain.StartReconciler(workflowCtx)
		}
		if env.Env.AgentQueueEnabled {
			if env.Env.AgentJobsQueueUrl == "" {
				log.Fatal("AGENT_JOBS_QUEUE_URL must be set when AGENT_QUEUE_ENABLED=true")
			}
			sqsClient, err := storage.GetSqsClient()
			if err != nil {
				log.Fatal(err)
			}
			agentdomain.SetQueue(jobs.NewSQSQueue(sqsClient, env.Env.AgentJobsQueueUrl))
		}
	}

	// ServeMux has no regex: a workspace wildcard conflicts with a literal segment like "auth", so one mux per literal.
	mux := http.NewServeMux()
	workspaceMux := http.NewServeMux()
	authMux := http.NewServeMux()
	oauthMux := http.NewServeMux()
	mcpMux := http.NewServeMux()

	mux.HandleFunc("GET /api", func(w http.ResponseWriter, r *http.Request) {
		httpx.SendString(w, http.StatusOK, i18n.ToLocalStringCtx(r.Context(), "Hello, World!"))
	})
	mux.Handle("/api/auth/", authMux)
	mux.Handle("/api/oauth/", oauthMux)
	mux.Handle("/.well-known/", oauthMux)
	mux.Handle("/mcp", mcpMux)
	mux.Handle("/api/", workspaceMux)

	dashboard.SetupHTTP("/api/{workspaceId}/dashboard", workspaceMux)
	notificationsapi.SetupHTTP("/api/{workspaceId}/notifications", workspaceMux)
	projects.SetupHTTP("/api/{workspaceId}/projects", workspaceMux)
	export.SetupHTTP("/api/{workspaceId}/export", workspaceMux)
	activity.SetupHTTP("/api/{workspaceId}/activity", workspaceMux)
	calendar.SetupHTTP("/api/{workspaceId}/calendar", workspaceMux)
	if env.Env.AgentsEnabled {
		agents.SetupHTTP("/api/{workspaceId}/agents", workspaceMux)
	}
	tasks.SetupHTTP("/api/{workspaceId}/tasks", workspaceMux)
	workflows.SetupHTTP("/api/{workspaceId}/workflows", workspaceMux)
	forms.SetupHTTP("/api/{workspaceId}/forms", workspaceMux)
	permissions.SetupHTTP("/api/{workspaceId}/permissions", workspaceMux)
	oauthapi.SetupHTTP(oauthMux)
	mcpapi.SetupHTTP(mcpMux)
	auth.SetupHTTP("/api/auth", authMux)
	go auth.MigrateTwoFactorSecrets()

	var rateLimitStore httpx.RateLimitStore = httpx.NewMemoryRateLimitStore()
	if client := dbx.GetRedisClient(); client != nil {
		rateLimitStore = httpx.NewRedisRateLimitStore(client)
	}

	var handler http.Handler = mux
	// the request deadline matches the server write timeout; per-route tuning belongs to MD-254
	handler = httpx.Timeout(5 * time.Minute)(handler)
	handler = httpx.RateLimit(rateLimitMax, time.Minute, httpx.ClientIP, rateLimitStore)(handler)
	handler = httpx.CSRF(env.Env.FrontendOrigin)(handler)
	handler = i18n.Middleware(handler)
	handler = httpx.CORS([]string{env.Env.FrontendOrigin}, true)(handler)
	handler = httpx.MetricsMiddleware(env.Env.AppName)(handler)
	handler = httpx.Logger(os.Stdout)(handler)
	handler = httpx.RequestID(handler)
	handler = httpx.Recover(handler)

	rootMux := http.NewServeMux()
	rootMux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// readiness, unlike liveness: an unreachable database must stop traffic even though the process is alive
	rootMux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		pool, err := dbx.GetPostgresDB()
		if err != nil || pool.Ping(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if client := dbx.GetRedisClient(); client != nil {
			if err := client.Ping(ctx).Err(); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	})
	// the scrape endpoint stays outside the rest of the chain: no rate limit, no CORS, no auth
	rootMux.Handle("GET /metrics", httpx.MetricsHandler())
	rootMux.Handle("/", handler)

	httpServer := &http.Server{
		Addr:              ":" + env.Env.Port,
		Handler:           rootMux,
		ReadHeaderTimeout: 30 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	log.Println("Server is running in "+env.Env.ServerMode+" mode on port:", env.Env.Port)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	// SIGTERM/SIGINT: let in-flight requests finish; 25s stays inside the k8s 30s grace period.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancelShutdown()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Println("forced shutdown after timeout:", err)
	}
	dbx.ClosePostgresDB()
	if mongoDB != nil {
		_ = mongoDB.Client().Disconnect(context.Background())
	}
}
