package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/joho/godotenv"
	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
	"github.com/thesahibnanda-max/star-tarot/frontend"
	"golang.org/x/sync/errgroup"
)

const shutdownTimeout = 15 * time.Second

type jobs interface {
	StartJobs()
	Shutdown(ctx context.Context) error
}

type server struct {
	name     string
	http     *http.Server
	listener net.Listener
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger, ".env"); err != nil {
		logger.Error("star-tarot stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, envFile string) error {
	if err := loadDotEnv(envFile); err != nil {
		return err
	}

	backendConfig, err := backend.LoadConfig()
	if err != nil {
		return err
	}
	frontendConfig, err := frontend.LoadConfig()
	if err != nil {
		return err
	}
	site, err := content.Load()
	if err != nil {
		return err
	}

	backendApp, err := backend.New(backendConfig, logger)
	if err != nil {
		return err
	}
	frontendApp, err := frontend.New(frontendConfig, frontend.Deps{
		Dist:         frontend.Dist(),
		BackendURL:   &url.URL{Scheme: "http", Host: backendConfig.ListenAddr},
		PixelEnabled: site.MetaPixelID != "",
		Logger:       logger,
	})
	if err != nil {
		return err
	}

	servers, err := listen(backendApp.Server(), frontendApp.Server())
	if err != nil {
		return errors.Join(err, backendApp.Shutdown(context.Background()))
	}
	return serve(ctx, logger, servers, backendApp)
}

func loadDotEnv(path string) error {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load %s: %w", path, err)
	}
	return nil
}

func listen(backendServer, frontendServer *http.Server) ([]server, error) {
	backendListener, err := net.Listen("tcp", backendServer.Addr)
	if err != nil {
		return nil, fmt.Errorf("backend listen: %w", err)
	}
	frontendListener, err := net.Listen("tcp", frontendServer.Addr)
	if err != nil {
		_ = backendListener.Close()
		return nil, fmt.Errorf("frontend listen: %w", err)
	}
	return []server{
		{name: "frontend", http: frontendServer, listener: frontendListener},
		{name: "backend", http: backendServer, listener: backendListener},
	}, nil
}

func serve(ctx context.Context, logger *slog.Logger, servers []server, background jobs) error {
	group, groupCtx := errgroup.WithContext(ctx)
	if background != nil {
		background.StartJobs()
	}

	for _, s := range servers {
		group.Go(func() error {
			logger.Info("listening", "server", s.name, "addr", s.listener.Addr().String())
			if err := s.http.Serve(s.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("%s: %w", s.name, err)
			}
			return nil
		})
	}

	group.Go(func() error {
		<-groupCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		logger.Info("shutting down")
		errs := lo.Map(servers, func(s server, _ int) error {
			return s.http.Shutdown(shutdownCtx)
		})
		if background != nil {
			errs = append(errs, background.Shutdown(shutdownCtx))
		}
		return errors.Join(errs...)
	})

	return group.Wait()
}
