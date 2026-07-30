package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mgo-framework/mgo/contracts"
	"github.com/mgo-framework/mgo/framework"
	"google.golang.org/grpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"netsentinel/internal/db"
	"netsentinel/internal/telemetry"
)

// AppContainer provides DI for the application
type AppContainer struct {
	db              *gorm.DB
	telemetryServer *telemetry.Server
	grpcServer      *grpc.Server
	httpServer      *telemetry.HTTPServer
	authManager     *telemetry.AuthManager
}

// DatabaseProvider creates and configures the database connection
func DatabaseProvider(container *AppContainer) contracts.Provider {
	return func(app *framework.Application) {
		// Load database configuration from environment
		dsn := fmt.Sprintf(
			"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
			getEnv("DB_HOST", "localhost"),
			getEnv("DB_PORT", "5432"),
			getEnv("DB_USER", "postgres"),
			getEnv("DB_PASSWORD", "postgres"),
			getEnv("DB_NAME", "netsentinel"),
			getEnv("DB_SSLMODE", "disable"),
		)

		log.Printf("connecting to database: %s\n", dsn)

		// Create database connection
		gormDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Info),
		})
		if err != nil {
			log.Fatalf("failed to connect to database: %v", err)
		}

		log.Println("database connected successfully")
		container.db = gormDB

		// Migrate schema
		if err := gormDB.AutoMigrate(db.MigrationModels()...); err != nil {
			log.Fatalf("failed to migrate schema: %v", err)
		}

		log.Println("schema migration completed")

		// Setup TimescaleDB hypertables
		repo := db.NewRepository(gormDB)
		if err := repo.SetupHypertables(); err != nil {
			log.Fatalf("failed to setup hypertables: %v", err)
		}

		log.Println("hypertables configured successfully")
	}
}

// AuthManagerProvider creates the authentication manager
func AuthManagerProvider(container *AppContainer) contracts.Provider {
	return func(app *framework.Application) {
		authMgr := telemetry.NewAuthManager()
		container.authManager = authMgr

		log.Println("auth manager initialized")

		// Register default agents from environment
		if agentID := getEnv("DEFAULT_AGENT_ID", ""); agentID != "" {
			if apiKey := getEnv("DEFAULT_AGENT_KEY", ""); apiKey != "" {
				if err := authMgr.RegisterAgent(agentID, apiKey); err != nil {
					log.Printf("warning: failed to register default agent: %v\n", err)
				} else {
					log.Printf("default agent registered: %s\n", agentID)
				}
			}
		}
	}
}

// TelemetryServerProvider creates the high-throughput telemetry server
func TelemetryServerProvider(container *AppContainer) contracts.Provider {
	return func(app *framework.Application) {
		if container.db == nil {
			log.Fatal("database not initialized")
		}
		if container.authManager == nil {
			log.Fatal("auth manager not initialized")
		}

		repo := db.NewRepository(container.db)
		telemetryServer := telemetry.NewServer(
			container.db,
			repo,
			container.authManager,
		)

		// Start worker pool
		if err := telemetryServer.Start(context.Background()); err != nil {
			log.Fatalf("failed to start telemetry server: %v", err)
		}

		container.telemetryServer = telemetryServer
		log.Println("telemetry server initialized with worker pool")
	}
}

// HTTPServerProvider creates and configures the REST API HTTP server
func HTTPServerProvider(container *AppContainer) contracts.Provider {
	return func(app *framework.Application) {
		if container.db == nil {
			log.Fatal("database not initialized")
		}
		if container.authManager == nil {
			log.Fatal("auth manager not initialized")
		}

		repo := db.NewRepository(container.db)
		httpPort := getEnv("HTTP_PORT", "8080")
		httpServer := telemetry.NewHTTPServer(
			":"+httpPort,
			repo,
			container.authManager,
		)

		container.httpServer = httpServer
		log.Printf("REST API server configured on port %s\n", httpPort)
	}
}

// GRPCServerProvider creates and configures the gRPC server
func GRPCServerProvider(container *AppContainer) contracts.Provider {
	return func(app *framework.Application) {
		if container.telemetryServer == nil {
			log.Fatal("telemetry server not initialized")
		}

		// Create gRPC server with default options
		grpcServer := grpc.NewServer(
			grpc.MaxRecvMsgSize(50 * 1024 * 1024), // 50MB max receive size
			grpc.MaxSendMsgSize(50 * 1024 * 1024), // 50MB max send size
		)

		// Register telemetry service
		// Note: This requires generated gRPC stubs from proto/agent.proto
		// Uncomment when protoc stubs are generated:
		// agentpb.RegisterAgentTelemetryServiceServer(grpcServer, container.telemetryServer)

		log.Println("gRPC server configured")
		container.grpcServer = grpcServer
	}
}

// main bootstraps the application with mgo framework
func main() {
	app := framework.New()
	container := &AppContainer{}

	// Register providers with DI container
	app.Bind(DatabaseProvider(container))
	app.Bind(AuthManagerProvider(container))
	app.Bind(TelemetryServerProvider(container))
	app.Bind(HTTPServerProvider(container))
	app.Bind(GRPCServerProvider(container))

	// Resolve providers
	app.Make()

	// Start HTTP server
	go func() {
		if err := container.httpServer.Start(); err != nil {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Start gRPC server
	grpcPort := getEnv("GRPC_PORT", "50051")
	listener, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("failed to listen on port %s: %v", grpcPort, err)
	}

	log.Printf("starting gRPC server on port %s\n", grpcPort)
	go func() {
		if err := container.grpcServer.Serve(listener); err != nil {
			log.Fatalf("gRPC server error: %v", err)
		}
	}()

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Health check routine
	go healthCheck(container)

	// Wait for shutdown signal
	<-sigChan
	log.Println("shutdown signal received")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Stop telemetry server
	if container.telemetryServer != nil {
		log.Println("stopping telemetry server...")
		container.telemetryServer.Stop()
	}

	// Stop HTTP server
	if container.httpServer != nil {
		log.Println("stopping HTTP server...")
		container.httpServer.Close()
	}

	// Stop gRPC server
	if container.grpcServer != nil {
		log.Println("stopping gRPC server...")
		container.grpcServer.GracefulStop()
	}

	// Close database connection
	if container.db != nil {
		log.Println("closing database connection...")
		sqlDB, _ := container.db.DB()
		_ = sqlDB.Close()
	}

	log.Println("server shutdown complete")
	os.Exit(0)
}

// healthCheck runs periodic health checks
func healthCheck(container *AppContainer) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		if container.telemetryServer != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := container.telemetryServer.HealthCheck(ctx); err != nil {
				log.Printf("health check failed: %v", err)
			}
			cancel()
		}
	}
}

// getEnv retrieves environment variable with default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
