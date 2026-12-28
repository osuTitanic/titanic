package state

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	"github.com/osuTitanic/titanic/internal/authentication"
	"github.com/osuTitanic/titanic/internal/bancho"
	"github.com/osuTitanic/titanic/internal/config"
	"github.com/osuTitanic/titanic/internal/database"
	"github.com/osuTitanic/titanic/internal/discord"
	"github.com/osuTitanic/titanic/internal/email"
	"github.com/osuTitanic/titanic/internal/location"
	"github.com/osuTitanic/titanic/internal/logging"
	"github.com/osuTitanic/titanic/internal/performance"
	"github.com/osuTitanic/titanic/internal/permissions"
	"github.com/osuTitanic/titanic/internal/rankings"
	"github.com/osuTitanic/titanic/internal/resources"
	"github.com/osuTitanic/titanic/internal/storage"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// State holds the application state, including database
// repositories, configuration, logger, storage & email services.
type State struct {
	*Repositories

	// Core components
	Config      *config.Config
	Logger      *slog.Logger
	Database    *gorm.DB
	Redis       *redis.Client
	Storage     storage.Storage
	StorageOsz2 storage.Storage
	Email       email.Email
	Officer     *discord.Officer
	Location    location.Provider

	// Services
	Permissions  permissions.Resolver
	Resources    *resources.BeatmapProvider
	Rankings     *rankings.RankingsService
	PPv1         *performance.PPv1Service
	PPv2         performance.IPPv2Service
	BanchoUsers  *bancho.StatusStore
	BanchoEvents *bancho.EventDispatcher

	// Authentication
	SessionStore    *authentication.WebsiteSessionStore
	SessionStoreApi *authentication.SessionStore
	CSRFStore       *authentication.CSRFStore
}

func NewState(environmentFiles ...string) (*State, error) {
	cfg, err := config.LoadConfig(environmentFiles...)
	if err != nil {
		return nil, fmt.Errorf("state: failed to load config: %w", err)
	}

	logLevel := slog.LevelInfo
	if cfg.Debug {
		logLevel = slog.LevelDebug
	}
	logging.SetDefault("titanic", logLevel)
	logger := slog.Default()

	// osz2-specific storage stays local only for now
	// bss is simply just way faster when using local storage
	// though, we should probabl add configuration for this in the future

	localStorage := storage.NewFileStorage(cfg.DataPath)
	var storageProvider storage.Storage = localStorage
	var storageOsz2 storage.Storage = localStorage
	var s3Config = cfg.S3Config()

	if cfg.S3Enabled && s3Config == nil {
		return nil, fmt.Errorf("state: S3 is enabled but S3 config is missing")
	}
	if cfg.S3Enabled {
		storageProvider, err = storage.NewS3Storage(*s3Config)
		if err != nil {
			return nil, fmt.Errorf("state: failed to create S3 storage: %w", err)
		}
	}

	if err := storageProvider.Setup(context.Background()); err != nil {
		return nil, fmt.Errorf("state: failed to setup storage: %w", err)
	}

	db, err := database.CreateSession(cfg)
	if err != nil {
		return nil, fmt.Errorf("state: failed to create database session: %w", err)
	}

	mailer, err := email.NewEmailFromConfig(cfg)
	if err != nil {
		database.CloseSession(db)
		return nil, fmt.Errorf("state: failed to create email service: %w", err)
	}

	if err := mailer.Setup(); err != nil {
		database.CloseSession(db)
		return nil, fmt.Errorf("state: failed to setup email service: %w", err)
	}

	geolocation := location.NewProvider(cfg.GeoLitePath, cfg.GeoLiteUrl)
	if err := geolocation.Setup(); err != nil {
		database.CloseSession(db)
		return nil, fmt.Errorf("state: failed to setup location service: %w", err)
	}

	redisPassword := ""
	if cfg.RedisPass != nil {
		redisPassword = *cfg.RedisPass
	}
	redisClient := redis.NewClient(&redis.Options{
		Addr:        net.JoinHostPort(cfg.RedisHost, strconv.Itoa(cfg.RedisPort)),
		Password:    redisPassword,
		PoolSize:    cfg.RedisPoolSize,
		PoolTimeout: time.Duration(cfg.RedisPoolTimeout) * time.Second,
	})
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		geolocation.Close()
		database.CloseSession(db)
		return nil, fmt.Errorf("state: failed to connect to Redis: %w", err)
	}

	repos := NewRepositories(db)

	beatmapResources := resources.NewBeatmapProvider(
		cfg, redisClient, storageProvider,
		repos.ResourceMirrors,
		repos.Beatmapsets,
	)
	if err := beatmapResources.Setup(context.Background()); err != nil {
		geolocation.Close()
		database.CloseSession(db)
		return nil, fmt.Errorf("state: failed to setup beatmap resources: %w", err)
	}

	ppv1Service := performance.NewPPv1Service(repos.Scores, repos.Beatmaps)
	ppv2Service := performance.NewPPv2Service(beatmapResources)
	ppv2Service.SetCacheLayer(performance.NewPPv2RedisCache(redisClient))

	return &State{
		Config:          cfg,
		Database:        db,
		Storage:         storageProvider,
		StorageOsz2:     storageOsz2,
		Logger:          logger,
		Email:           mailer,
		Officer:         discord.NewOfficerFromConfig(cfg),
		Location:        geolocation,
		Redis:           redisClient,
		Repositories:    repos,
		Resources:       beatmapResources,
		PPv1:            ppv1Service,
		PPv2:            ppv2Service,
		BanchoUsers:     bancho.NewStatusStore(redisClient),
		BanchoEvents:    bancho.NewEventDispatcher(redisClient),
		Rankings:        rankings.NewRankingsService(redisClient),
		Permissions:     permissions.New(repos.Permissions, repos.Groups),
		CSRFStore:       authentication.NewCSRFStore(redisClient),
		SessionStore:    authentication.NewWebsiteSessionStore(redisClient),
		SessionStoreApi: authentication.NewSessionStore(redisClient),
	}, nil
}

// DatabaseTransaction executes the given function within a database transaction.
// Example usage:
//
//	err := state.DatabaseTransaction(func(repos *Repositories) error {
//	    // Perform database operations using repos
//	 	repos.User.Create(...)
//
//		// If an error is returned, the transaction will be rolled back
//	    // If nil is returned, the transaction will be committed
//	    return nil
//	})
func (state *State) DatabaseTransaction(fn func(repositories *Repositories) error) error {
	if state == nil || state.Database == nil {
		return fmt.Errorf("state: database is not initialized")
	}
	return state.Database.Transaction(func(tx *gorm.DB) error {
		return fn(NewRepositories(tx))
	})
}

// Close gracefully closes the state
func (state *State) Close() error {
	if state == nil {
		return nil
	}
	var locationErr error
	var databaseErr error

	if state.Location != nil {
		if err := state.Location.Close(); err != nil {
			locationErr = fmt.Errorf("state: failed to close location service: %w", err)
		}
	}
	if state.Database != nil {
		if err := database.CloseSession(state.Database); err != nil {
			databaseErr = fmt.Errorf("state: failed to close database: %w", err)
		}
	}

	return errors.Join(locationErr, databaseErr)
}
