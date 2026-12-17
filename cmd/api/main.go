package main

import (
	agentdomain "bizMate/agents"
	"bizMate/apis/activity"
	"bizMate/apis/agents"
	"bizMate/apis/auth"
	"bizMate/apis/calendar"
	"bizMate/apis/dashboard"
	"bizMate/apis/export"
	"bizMate/apis/forms"
	mcpapi "bizMate/apis/mcp"
	"bizMate/apis/notifications"
	oauthapi "bizMate/apis/oauth"
	"bizMate/apis/permissions"
	"bizMate/apis/projects"
	"bizMate/apis/tasks"
	"bizMate/apis/workflows"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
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

	utils.SetupEnv("cmd/api/.env.local")
	utils.ValidateAPIEnv()
}

func main() {
	rateLimitMax := utils.RateLimitMax()
	mongoDB, err := utils.GetMongoDB()
	if err != nil {
		log.Fatal(err)
	}
	if err := repository.CreateMongoCollectionIndices(context.Background(), mongoDB); err != nil {
		log.Fatal("create MongoDB indexes: ", err)
	}
	if err := repository.EnsureActivityTTL(context.Background(), mongoDB, utils.Env.RetentionEnabled); err != nil {
		log.Fatal("configure activity retention: ", err)
	}

	utils.InitLogsLocalPubSub()
	mailer.StartOutboxWorker()
	notifications.StartEmailDigestWorker()
	notifications.StartTaskReminderWorker()
	calendar.StartCalendarReminderWorker()
	utils.StartCleanupWorker()
	workflowCtx, stopWorkflow := context.WithCancel(context.Background())
	defer stopWorkflow()

	// SSE listeners across API instances wake up from Postgres NOTIFY
	if pgConn, err := utils.GetPostgresDB(); err == nil {
		agentdomain.ListenForRunNotifications(workflowCtx, pgConn)
	} else {
		log.Println("agent run notifications disabled:", err)
	}
	if utils.Env.WorkflowQueueEnabled {
		if utils.Env.WorkflowJobsQueueUrl == "" {
			log.Fatal("WORKFLOW_JOBS_QUEUE_URL must be set when WORKFLOW_QUEUE_ENABLED=true")
		}
		sqsClient, err := utils.GetSqsClient()
		if err != nil {
			log.Fatal(err)
		}
		// the worker owns execution and the scheduler; this process only enqueues, so no run executes twice
		workflow.SetQueue(utils.NewSQSQueue(sqsClient, utils.Env.WorkflowJobsQueueUrl))
	} else {
		pgConn, err := utils.GetPostgresDB()
		if err != nil {
			log.Fatal(err)
		}
		workflow.StartScheduler(workflowCtx, repository.New(pgConn))
	}

	// AGENTS_ENABLED is the global kill switch: without it no agent routes, scheduler or queue are wired at all.
	if utils.Env.AgentsEnabled {
		// without a queue the API executes agent runs inline (single-process dev) and therefore also owns the scheduler
		if !utils.Env.AgentQueueEnabled {
			agentdomain.StartScheduler(workflowCtx, nil)
			agentdomain.StartReconciler(workflowCtx)
		}
		if utils.Env.AgentQueueEnabled {
			if utils.Env.AgentJobsQueueUrl == "" {
				log.Fatal("AGENT_JOBS_QUEUE_URL must be set when AGENT_QUEUE_ENABLED=true")
			}
			sqsClient, err := utils.GetSqsClient()
			if err != nil {
				log.Fatal(err)
			}
			agentdomain.SetQueue(utils.NewSQSQueue(sqsClient, utils.Env.AgentJobsQueueUrl))
		}
	}

	// ServeMux has no regex: a workspace wildcard conflicts with a literal segment like "auth", so one mux per literal.
	mux := http.NewServeMux()
	workspaceMux := http.NewServeMux()
	authMux := http.NewServeMux()
	oauthMux := http.NewServeMux()
	mcpMux := http.NewServeMux()

	mux.HandleFunc("GET /api", func(w http.ResponseWriter, r *http.Request) {
		utils.SendString(w, http.StatusOK, i18n.ToLocalStringCtx(r.Context(), "Hello, World!"))
	})
	mux.Handle("/api/auth/", authMux)
	mux.Handle("/api/oauth/", oauthMux)
	mux.Handle("/.well-known/", oauthMux)
	mux.Handle("/mcp", mcpMux)
	mux.Handle("/api/", workspaceMux)

	dashboard.SetupHTTP("/api/{workspaceId}/dashboard", workspaceMux)
	notifications.SetupHTTP("/api/{workspaceId}/notifications", workspaceMux)
	projects.SetupHTTP("/api/{workspaceId}/projects", workspaceMux)
	export.SetupHTTP("/api/{workspaceId}/export", workspaceMux)
	activity.SetupHTTP("/api/{workspaceId}/activity", workspaceMux)
	calendar.SetupHTTP("/api/{workspaceId}/calendar", workspaceMux)
	if utils.Env.AgentsEnabled {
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

	var rateLimitStore utils.RateLimitStore = utils.NewMemoryRateLimitStore()
	if client := utils.GetRedisClient(); client != nil {
		rateLimitStore = utils.NewRedisRateLimitStore(client)
	}

	var handler http.Handler = mux
	// the request deadline matches the server write timeout; per-route tuning belongs to MD-254
	handler = utils.Timeout(5 * time.Minute)(handler)
	handler = utils.RateLimit(rateLimitMax, time.Minute, utils.ClientIP, rateLimitStore)(handler)
	handler = utils.CSRF(utils.Env.FrontendOrigin)(handler)
	handler = i18n.Middleware(handler)
	handler = utils.CORS([]string{utils.Env.FrontendOrigin}, true)(handler)
	handler = utils.MetricsMiddleware(utils.Env.AppName)(handler)
	handler = utils.Logger(os.Stdout)(handler)
	handler = utils.RequestID(handler)
	handler = utils.Recover(handler)

	rootMux := http.NewServeMux()
	rootMux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// readiness, unlike liveness: an unreachable database must stop traffic even though the process is alive
	rootMux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		pool, err := utils.GetPostgresDB()
		if err != nil || pool.Ping(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if client := utils.GetRedisClient(); client != nil {
			if err := client.Ping(ctx).Err(); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	})
	// the scrape endpoint stays outside the rest of the chain: no rate limit, no CORS, no auth
	rootMux.Handle("GET /metrics", utils.MetricsHandler())
	rootMux.Handle("/", handler)

	httpServer := &http.Server{
		Addr:              ":" + utils.Env.Port,
		Handler:           rootMux,
		ReadHeaderTimeout: 30 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	log.Println("Server is running in "+utils.Env.ServerMode+" mode on port:", utils.Env.Port)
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
	utils.ClosePostgresDB()
	if mongoDB != nil {
		_ = mongoDB.Client().Disconnect(context.Background())
	}
}
