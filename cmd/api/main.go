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
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/contrib/fiberi18n/v2"
	"github.com/ansrivas/fiberprometheus/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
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
	server, err := utils.NewServer()
	if err != nil {
		log.Fatal(err)
	}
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

	app := fiber.New(server.AppConfig)
	app.Use(utils.RequestID)

	// registered before the limiter so orchestrator probes never hit the rate budget
	app.Get("/health", func(ctx *fiber.Ctx) error {
		return ctx.SendStatus(fiber.StatusOK)
	})

	// the scrape endpoint stays outside the rest of the chain: no rate limit,
	// no CORS, no auth
	metrics := fiberprometheus.New(utils.Env.AppName)
	metrics.RegisterAt(app, "/metrics")

	app.Use(recover.New())
	app.Use(metrics.Middleware)
	app.Use(cors.New(server.CorsConfig))
	// before auth/CSRF/limiter so their errors can be localized too
	app.Use(fiberi18n.New(&server.I18nConfig))
	app.Use(utils.CheckCSRFForCookieAuth)
	app.Use(limiter.New(server.RateLimitConfig))
	app.Use(logger.New(logger.Config{
		Format: "${time} ${status} ${latency} ${method} ${path} req=${respHeader:X-Request-Id}\n",
	}))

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
		// the worker process owns execution and the scheduler; this process
		// only enqueues, so one API instance never executes a run twice
		workflow.SetQueue(utils.NewSQSQueue(sqsClient, utils.Env.WorkflowJobsQueueUrl))
	} else {
		workflow.StartWorker()
	}

	// without a queue the API executes agent runs inline (single-process dev)
	// and therefore also owns the scheduler
	if !utils.Env.AgentQueueEnabled {
		agentdomain.StartScheduler(workflowCtx, nil)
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

	app.Get("/api", func(ctx *fiber.Ctx) error {
		return ctx.SendString(i18n.ToLocalString(ctx, "Hello, World!"))
	})

	auth.Setup("/api/auth", app)
	go auth.MigrateTwoFactorSecrets()
	export.Setup("/api/:workspaceId/export", app)
	forms.Setup("/api/:workspaceId/forms", app)
	permissions.Setup("/api/:workspaceId/permissions", app)
	oauthapi.Setup(app)
	mcpapi.Setup(app)
	activity.Setup("/api/:workspaceId/activity", app)
	calendar.Setup("/api/:workspaceId/calendar", app)
	dashboard.Setup("/api/:workspaceId/dashboard", app)
	notifications.Setup("/api/:workspaceId/notifications", app)
	tasks.Setup("/api/:workspaceId/tasks", app)
	projects.Setup("/api/:workspaceId/projects", app)
	workflows.Setup("/api/:workspaceId/workflows", app)
	agents.Setup("/api/:workspaceId/agents", app)

	log.Println("Server is running in "+utils.Env.ServerMode+" mode on port:", utils.Env.Port)
	go func() {
		if err := app.Listen(":" + utils.Env.Port); err != nil {
			log.Fatal(err)
		}
	}()

	// SIGTERM/SIGINT: let in-flight requests finish (docker stop, k8s rollouts)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
		log.Println("forced shutdown after timeout:", err)
	}
	utils.ClosePostgresDB()
	if mongoDB != nil {
		_ = mongoDB.Client().Disconnect(context.Background())
	}
}
