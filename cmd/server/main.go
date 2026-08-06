// Command server is the NetSentinel control plane: it ingests agent telemetry
// over gRPC and serves the dashboard REST API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"

	appc "github.com/mgo-framework/mgo/contracts/app"
	"github.com/mgo-framework/mgo/framework/conf"
	"github.com/mgo-framework/mgo/framework/mgo"
	"google.golang.org/grpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"netsentinel/internal/db"
	"netsentinel/internal/telemetry"
)

func main() {
	cfg, err := conf.NewLoader().DotEnv(".env", true).Env("NETSENTINEL_").Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}

	app := mgo.New(mgo.WithConfig(cfg), mgo.WithProviders(&serverProvider{}))
	if err := app.Run(context.Background()); err != nil {
		slog.Error("app failed", "error", err)
		os.Exit(1)
	}
}

// serverProvider owns the control plane's dependencies. They are built in Boot
// rather than Register because they open connections, and Register must only
// bind into the container.
type serverProvider struct {
	gormDB     *gorm.DB
	telemetry  *telemetry.Server
	httpServer *telemetry.HTTPServer
	grpcServer *grpc.Server
}

func (p *serverProvider) Register(app appc.App) error { return nil }

func (p *serverProvider) Boot(ctx context.Context, app appc.App) error {
	cfg := app.Config()
	log := slog.Default()

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.String("db.host", "localhost"),
		cfg.String("db.port", "5432"),
		cfg.String("db.user", "postgres"),
		cfg.String("db.password", "postgres"),
		cfg.String("db.name", "netsentinel"),
		cfg.String("db.sslmode", "disable"),
	)

	gormDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	p.gormDB = gormDB

	if err := gormDB.AutoMigrate(db.MigrationModels()...); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}

	httpAddr := ":" + cfg.String("http.port", "8080")
	grpcAddr := ":" + cfg.String("grpc.port", "50051")

	// NewServer builds its own repository and auth manager, and Start
	// configures the TimescaleDB hypertables.
	p.telemetry = telemetry.NewServer(gormDB, httpAddr, grpcAddr)
	if err := p.telemetry.Start(ctx); err != nil {
		return fmt.Errorf("start telemetry server: %w", err)
	}

	authMgr := telemetry.NewAuthManager()
	if agentID := cfg.String("default.agent.id", ""); agentID != "" {
		if apiKey := cfg.String("default.agent.key", ""); apiKey != "" {
			if err := authMgr.RegisterAgent(agentID, apiKey); err != nil {
				return fmt.Errorf("register default agent: %w", err)
			}
			log.Info("default agent registered", "agent_id", agentID)
		}
	}

	p.httpServer = telemetry.NewHTTPServer(httpAddr, db.NewRepository(gormDB), authMgr)

	p.grpcServer = grpc.NewServer(
		grpc.MaxRecvMsgSize(50*1024*1024),
		grpc.MaxSendMsgSize(50*1024*1024),
	)
	// Registering the telemetry service needs the generated stubs from
	// proto/agent.proto, which are not committed yet.

	app.AddRunner(&httpRunner{server: p.httpServer})
	app.AddRunner(&grpcRunner{server: p.grpcServer, addr: grpcAddr, log: log})

	return nil
}

// Close runs in reverse boot order, after the runners have stopped.
func (p *serverProvider) Close(ctx context.Context) error {
	if p.telemetry != nil {
		if err := p.telemetry.Stop(ctx); err != nil {
			return fmt.Errorf("stop telemetry server: %w", err)
		}
	}

	if p.gormDB != nil {
		sqlDB, err := p.gormDB.DB()
		if err != nil {
			return fmt.Errorf("database handle: %w", err)
		}
		return sqlDB.Close()
	}

	return nil
}

type httpRunner struct {
	server *telemetry.HTTPServer
}

func (r *httpRunner) Name() string { return "http" }

func (r *httpRunner) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() { errCh <- r.server.Start() }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return r.server.Close()
	}
}

type grpcRunner struct {
	server *grpc.Server
	addr   string
	log    *slog.Logger
}

func (r *grpcRunner) Name() string { return "grpc" }

func (r *grpcRunner) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", r.addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", r.addr, err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- r.server.Serve(listener) }()
	r.log.Info("gRPC server listening", "addr", r.addr)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		r.server.GracefulStop()
		return nil
	}
}

var (
	_ appc.Provider = (*serverProvider)(nil)
	_ appc.Bootable = (*serverProvider)(nil)
	_ appc.Closable = (*serverProvider)(nil)
	_ appc.Runner   = (*httpRunner)(nil)
	_ appc.Runner   = (*grpcRunner)(nil)
)
