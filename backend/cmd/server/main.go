// Command baz-server runs the BAZ Voice Studio backend.
//
// Usage:
//
//	baz-server [api]               Start the HTTP API (default)
//	baz-server migrate up          Apply all pending migrations
//	baz-server migrate down        Roll back the most recent migration
//	baz-server migrate status      List migrations and their state
//	baz-server worker              Run the task worker on its own
//	baz-server queue ping          Send a diagnostic task and wait for its event
//	baz-server registry check      Validate the model catalog (no database needed)
//	baz-server registry sync       Validate the catalog and write it to the database
//	baz-server registry status     List catalog models stored in the database
//	baz-server registry hub-check [key]  Compare catalog versions with the Hugging Face Hub
//	baz-server downloads           List model downloads stored in the database
//	baz-server version             Print build information
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/app"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/download"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/events"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/hfhub"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/install"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/logging"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/models"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/system"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/queue"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/redisx"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/registry"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/sysmon"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	cmd := "api"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "api":
		return runAPI(ctx, stderr)
	case "migrate":
		return runMigrate(ctx, args[1:], stdout, stderr)
	case "worker":
		return runWorker(ctx, stderr)
	case "queue":
		return runQueue(ctx, args[1:], stdout, stderr)
	case "registry":
		return runRegistry(ctx, args[1:], stdout, stderr)
	case "downloads":
		return runDownloads(ctx, args[1:], stdout, stderr)
	case "version":
		_, err := fmt.Fprintf(stdout, "baz-server %s (%s)\n", version.Version, version.Commit)
		return err
	default:
		return fmt.Errorf("bilinmeyen komut %q (kullanılabilir: api, migrate, worker, queue, registry, downloads, version)", cmd)
	}
}

// bootstrap loads configuration and builds the logger.
func bootstrap(ctx context.Context, logOut io.Writer) (config.Config, *slog.Logger, error) {
	envFiles := []string{".env", "../.env"}
	if path := os.Getenv("BAZ_ENV_FILE"); path != "" {
		envFiles = []string{path}
	}
	dotenv, envFile, err := config.LoadDotEnvFile(envFiles...)
	if err != nil {
		return config.Config{}, nil, err
	}
	cfg, err := config.Load(config.MergeEnviron(dotenv, os.Environ()))
	if err != nil {
		return config.Config{}, nil, err
	}
	logger, err := logging.New(logOut, cfg)
	if err != nil {
		return config.Config{}, nil, err
	}
	if envFile != "" {
		logger.DebugContext(ctx, ".env dosyası yüklendi", slog.String("path", envFile))
	}
	return cfg, logger, nil
}

func connectDB(ctx context.Context, cfg config.Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	return database.Connect(ctx, database.Options{
		URL:            cfg.Database.URL,
		MaxConns:       cfg.Database.MaxConns,
		ConnectTimeout: cfg.Database.ConnectTimeout,
	}, logger)
}

func connectRedis(ctx context.Context, cfg config.Config, logger *slog.Logger) (*redis.Client, error) {
	return redisx.Connect(ctx, redisx.Options{URL: cfg.Redis.URL, ConnectTimeout: cfg.Redis.ConnectTimeout}, logger)
}

// startWorker creates a worker with every module's task handlers and starts it.
func startWorker(ctx context.Context, cfg config.Config, rdb *redis.Client, pool *pgxpool.Pool, root storage.Root, logger *slog.Logger) (*queue.Worker, error) {
	w := queue.NewWorker(rdb, queue.WorkerOptions{
		Concurrency:     cfg.Worker.Concurrency,
		ShutdownTimeout: cfg.API.ShutdownTimeout,
		Logger:          logger,
	})
	bus := events.NewBus(rdb, "worker", logger)
	system.NewTaskHandlers(bus).Register(w.Mux())

	q := dbgen.New(pool)
	runner := download.NewRunner(q, root, download.Options{
		Endpoint:  hfEndpoint(cfg),
		UserAgent: "baz-voice-studio/" + version.Version,
		Notify:    downloadNotifier(q, bus, logger),
		Logger:    logger.With(slog.String("component", "download")),
	})
	runner.Register(w.Mux())
	installer := install.NewRunner(q, root, install.Options{
		UV:          findUV(cfg, logger),
		RuntimesDir: runtimesDir(cfg),
		Notify:      installationNotifier(q, bus, logger),
		Logger:      logger.With(slog.String("component", "install")),
	})
	installer.Register(w.Mux())

	if err := w.Start(); err != nil {
		return nil, err
	}
	// After Start: requeued tasks must find a running worker.
	qc := queue.NewClient(rdb)
	if err := download.Recover(ctx, q, download.QueueEnqueuer{Client: qc}, logger); err != nil {
		logger.WarnContext(ctx, "indirmeler toparlanamadı", slog.Any("error", err))
	}
	if err := install.Recover(ctx, q, root, install.QueueEnqueuer{Client: qc}, logger); err != nil {
		logger.WarnContext(ctx, "kurulumlar toparlanamadı", slog.Any("error", err))
	}
	return w, nil
}

func hfEndpoint(cfg config.Config) string {
	if cfg.Registry.HFEndpoint != "" {
		return cfg.Registry.HFEndpoint
	}
	return hfhub.DefaultEndpoint
}

// downloadNotifier publishes model.download.updated with the current row.
func downloadNotifier(q *dbgen.Queries, bus *events.Bus, logger *slog.Logger) func(context.Context, uuid.UUID) {
	return func(ctx context.Context, id uuid.UUID) {
		// The state change is already stored; a cancelled request must not
		// swallow its event.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		d, err := q.GetDownload(ctx, id)
		if err != nil {
			return // deleted meanwhile
		}
		if _, err := bus.Publish(ctx, download.EventUpdated, download.ToAPI(d)); err != nil {
			logger.DebugContext(ctx, "indirme olayı yayınlanamadı", slog.Any("error", err))
		}
	}
}

// installationNotifier publishes model.installation.updated with the current row.
func installationNotifier(q *dbgen.Queries, bus *events.Bus, logger *slog.Logger) func(context.Context, uuid.UUID) {
	return func(ctx context.Context, id uuid.UUID) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		i, err := q.GetInstallation(ctx, id)
		if err != nil {
			return // removed meanwhile
		}
		if _, err := bus.Publish(ctx, install.EventUpdated, install.ToAPI(i)); err != nil {
			logger.DebugContext(ctx, "kurulum olayı yayınlanamadı", slog.Any("error", err))
		}
	}
}

// runtimesDir is registry/runtimes next to the catalog (ADR-030). Empty when
// the catalog cannot be found; installations then fail with a clear reason.
func runtimesDir(cfg config.Config) string {
	dir, err := registry.FindDir(cfg.Registry.Dir)
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "runtimes")
}

// findUV resolves the uv executable: BAZ_UV_PATH, then PATH, then uv's
// default install location (a GUI-started process may have a short PATH).
func findUV(cfg config.Config, logger *slog.Logger) string {
	if cfg.Storage.UVPath != "" {
		return cfg.Storage.UVPath
	}
	if p, err := exec.LookPath("uv"); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "uv")
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	logger.Warn("uv bulunamadı; model kurulumları başarısız olur (BAZ_UV_PATH)")
	return ""
}

func openStorage(ctx context.Context, cfg config.Config, logger *slog.Logger) (storage.Root, error) {
	root, err := storage.Open(cfg.Storage.DataDir)
	if err != nil {
		return root, err
	}
	logger.InfoContext(ctx, "veri dizini", slog.String("path", root.Dir()))
	return root, nil
}

func runAPI(ctx context.Context, logOut io.Writer) error {
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}

	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.Database.AutoMigrate {
		if err := migrateUp(ctx, pool, logger); err != nil {
			return err
		}
	}

	// Katalog her açılışta senkronlanır; geçersiz katalogla API başlamaz (ADR-024).
	if _, err := syncRegistry(ctx, cfg, pool, logger); err != nil {
		return err
	}

	rdb, err := connectRedis(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	engineClient, err := engine.NewClient(cfg.Engine.URL, cfg.Engine.Token)
	if err != nil {
		return err
	}
	if cfg.Engine.Token == "" {
		logger.WarnContext(ctx, "BAZ_ENGINE_TOKEN tanımlı değil; AI engine kullanılamaz ('make setup')")
	}

	root, err := openStorage(ctx, cfg, logger)
	if err != nil {
		return err
	}

	// Kaynak ölçümü: disk kullanımı, veri dizininin dosya sistemi için raporlanır.
	sampler := sysmon.New(nil, sysmon.DefaultInterval, root.Dir(), logger)
	samplerCtx, stopSampler := context.WithCancel(ctx)
	defer stopSampler()
	go sampler.Run(samplerCtx)

	hubChecker, err := newHubChecker(cfg, pool)
	if err != nil {
		return err
	}

	apiBus := events.NewBus(rdb, "api", logger)
	queries := dbgen.New(pool)
	queueClient := queue.NewClient(rdb)
	defer func() { _ = queueClient.Close() }()
	downloadService := download.NewService(queries, download.QueueEnqueuer{Client: queueClient}, root,
		downloadNotifier(queries, apiBus, logger), logger)
	installService := install.NewService(queries, install.QueueEnqueuer{Client: queueClient}, root,
		runtimesDir(cfg), installationNotifier(queries, apiBus, logger), logger)

	deps := app.Deps{
		DB:         pool,
		Redis:      app.PingFunc(func(ctx context.Context) error { return rdb.Ping(ctx).Err() }),
		Engine:     engineClient,
		EngineInfo: engineClient,
		Resources:  sampler,
		Activity:   dbgen.New(pool),
		Models:     dbgen.New(pool),
		ModelHub:   hubChecker,
		Downloads:  downloadService,
		Events:     apiBus,

		Installations: installService,
	}
	if cfg.Worker.Embedded {
		worker, err := startWorker(ctx, cfg, rdb, pool, root, logger)
		if err != nil {
			return err
		}
		// Runs after the HTTP server has stopped (defers are LIFO).
		defer worker.Shutdown()
		deps.Worker = worker
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.API.Addr())
	if err != nil {
		return fmt.Errorf("%s dinlenemedi: %w", cfg.API.Addr(), err)
	}

	logger.InfoContext(ctx, "BAZ Voice Studio API başlatıldı",
		slog.String("addr", "http://"+ln.Addr().String()),
		slog.String("env", cfg.Env),
		slog.String("version", version.Version),
		slog.Bool("embedded_worker", cfg.Worker.Embedded),
	)
	recordEvent(ctx, pool, logger, "api.started", "API başlatıldı.")

	runErr := app.New(cfg, logger, deps).Run(ctx, ln)

	recordEvent(context.WithoutCancel(ctx), pool, logger, "api.stopped", "API kapatıldı.")
	return runErr
}

func migrateUp(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	m, err := database.NewMigrator(pool)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()
	return m.Up(ctx, logger)
}

func runMigrate(ctx context.Context, args []string, stdout, logOut io.Writer) error {
	if len(args) != 1 {
		return errors.New("kullanım: baz-server migrate up|down|status")
	}
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}
	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	m, err := database.NewMigrator(pool)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()

	switch args[0] {
	case "up":
		return m.Up(ctx, logger)
	case "down":
		return m.Down(ctx, logger)
	case "status":
		states, err := m.Status(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "SÜRÜM\tDURUM\tDOSYA")
		for _, s := range states {
			state := "bekliyor"
			if s.Applied {
				state = "uygulandı"
			}
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\n", s.Version, state, s.Name)
		}
		return tw.Flush()
	default:
		return fmt.Errorf("bilinmeyen migrate komutu %q (up, down, status)", args[0])
	}
}

// recordEvent writes a lifecycle event. Failures are logged, never fatal.
func recordEvent(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, code, message string) {
	payload, _ := json.Marshal(map[string]string{"version": version.Version, "commit": version.Commit})
	_, err := dbgen.New(pool).InsertSystemEvent(ctx, dbgen.InsertSystemEventParams{
		Level:   "INFO",
		Source:  "api",
		Code:    code,
		Message: message,
		Payload: payload,
	})
	if err != nil {
		logger.WarnContext(ctx, "sistem olayı kaydedilemedi", slog.String("code", code), slog.Any("error", err))
	}
}

func runWorker(ctx context.Context, logOut io.Writer) error {
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}
	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()
	root, err := openStorage(ctx, cfg, logger)
	if err != nil {
		return err
	}
	rdb, err := connectRedis(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	worker, err := startWorker(ctx, cfg, rdb, pool, root, logger)
	if err != nil {
		return err
	}
	<-ctx.Done()
	worker.Shutdown()
	return nil
}

// runQueue implements "queue ping": enqueue a system:ping task and wait for
// the worker's system.ping.completed event. Proves the full path end to end.
func runQueue(ctx context.Context, args []string, stdout, logOut io.Writer) error {
	if len(args) != 1 || args[0] != "ping" {
		return errors.New("kullanım: baz-server queue ping")
	}
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}
	rdb, err := connectRedis(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// Subscribe first so the completion event cannot be missed.
	sub, err := events.NewBus(rdb, "cli", logger).Subscribe(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = sub.Close() }()

	client := queue.NewClient(rdb)
	defer func() { _ = client.Close() }()

	start := time.Now()
	task, err := system.NewPingTask("baz-server queue ping", start)
	if err != nil {
		return err
	}
	info, err := client.Enqueue(ctx, task)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "görev kuyruğa eklendi: %s (kuyruk: %s)\n", info.ID, info.Queue)

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("görev %s 15 sn içinde işlenmedi; worker çalışıyor mu? (make api-dev veya baz-server worker)", info.ID)
		case ev, ok := <-sub.C:
			if !ok {
				return errors.New("olay aboneliği beklenmedik şekilde kapandı")
			}
			if ev.Type != system.EventPingCompleted {
				continue
			}
			var done system.PingCompleted
			if err := json.Unmarshal(ev.Data, &done); err != nil || done.TaskID != info.ID {
				continue
			}
			_, err := fmt.Fprintf(stdout,
				"görev işlendi: kaynak=%s kuyruk_gecikmesi=%.2f ms toplam=%.2f ms\n",
				ev.Source, done.QueueLatencyMS, float64(time.Since(start).Microseconds())/1000)
			return err
		}
	}
}

// syncRegistry loads, validates and writes the model catalog.
func syncRegistry(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) (registry.SyncResult, error) {
	dir, err := registry.FindDir(cfg.Registry.Dir)
	if err != nil {
		return registry.SyncResult{}, err
	}
	cat, err := registry.Load(dir)
	if err != nil {
		return registry.SyncResult{}, err
	}
	res, err := registry.Sync(ctx, pool, cat)
	if err != nil {
		return res, err
	}
	logger.InfoContext(ctx, "model kataloğu senkronlandı",
		slog.String("dir", dir),
		slog.Int("models", len(cat.Entries)),
		slog.Any("added", res.Added),
		slog.Any("updated", res.Updated),
		slog.Any("removed", res.Removed),
		slog.Int("unchanged", len(res.Unchanged)),
	)
	return res, nil
}

// newHubChecker compares catalog versions with the Hugging Face Hub (ADR-027).
func newHubChecker(cfg config.Config, pool *pgxpool.Pool) (models.HubCheckerFunc, error) {
	client, err := hfhub.New(cfg.Registry.HFEndpoint, version.Version, nil)
	if err != nil {
		return nil, err
	}
	q := dbgen.New(pool)
	return func(ctx context.Context, modelID uuid.UUID) error {
		_, err := registry.CheckHub(ctx, q, client, modelID)
		return err
	}, nil
}

func runRegistry(ctx context.Context, args []string, stdout, logOut io.Writer) error {
	usage := errors.New("kullanım: baz-server registry check|sync|status|hub-check [model]")
	if len(args) == 0 || (args[0] != "hub-check" && len(args) != 1) || len(args) > 2 {
		return usage
	}
	switch args[0] {
	case "check":
		// Veritabanı ve .env gerektirmez; CI ve elle düzenleme sonrası için.
		dir, err := registry.FindDir(os.Getenv("BAZ_REGISTRY_DIR"))
		if err != nil {
			return err
		}
		cat, err := registry.Load(dir)
		if err != nil {
			return err
		}
		versions := 0
		for _, e := range cat.Entries {
			versions += len(e.Versions)
		}
		_, err = fmt.Fprintf(stdout, "Model kataloğu geçerli: %d model, %d sürüm (%s)\n", len(cat.Entries), versions, dir)
		return err
	case "sync", "status", "hub-check":
	default:
		return fmt.Errorf("bilinmeyen registry komutu %q (check, sync, status, hub-check)", args[0])
	}

	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}
	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	if args[0] == "sync" {
		res, err := syncRegistry(ctx, cfg, pool, logger)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "Eklenen: %d · Güncellenen: %d · Kaldırılan: %d · Değişmeyen: %d\n",
			len(res.Added), len(res.Updated), len(res.Removed), len(res.Unchanged))
		return err
	}

	if args[0] == "hub-check" {
		return runHubCheck(ctx, cfg, pool, args[1:], stdout)
	}

	rows, err := dbgen.New(pool).ListCatalogSummary(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "MODEL\tGÖREV\tDURUM\tTİCARİ KULLANIM\tAKTİF SÜRÜM")
	for _, r := range rows {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\n", r.ModelKey, r.Task, r.CatalogStatus, r.LicenseCommercialUse, r.ActiveVersions)
	}
	return tw.Flush()
}

// errHubProblems makes `registry hub-check` exit non-zero when the catalog
// disagrees with the Hub, so a catalog maintainer notices.
var errHubProblems = errors.New("katalog Hugging Face ile uyuşmuyor ya da kontrol tamamlanamadı")

// runHubCheck compares every active catalog model (or one) with the Hub.
func runHubCheck(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, keys []string, stdout io.Writer) error {
	client, err := hfhub.New(cfg.Registry.HFEndpoint, version.Version, nil)
	if err != nil {
		return err
	}
	q := dbgen.New(pool)
	if len(keys) == 0 {
		rows, err := q.ListCatalogSummary(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.CatalogStatus == "active" {
				keys = append(keys, r.ModelKey)
			}
		}
	}

	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "MODEL\tSÜRÜM\tSONUÇ\tAYRINTI")
	problems := false
	for _, key := range keys {
		m, err := q.GetCatalogModel(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%q anahtarlı bir model katalogda yok", key)
		}
		if err != nil {
			return err
		}
		outcomes, err := registry.CheckHub(ctx, q, client, m.ID)
		if err != nil {
			return err
		}
		for _, o := range outcomes {
			detail := o.Error
			for i, issue := range o.Issues {
				if i > 0 {
					detail += ", "
				}
				detail += issue.Path + ": " + issue.Kind
			}
			if o.Status != registry.HubVerified {
				problems = true
			}
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", key, o.Version, o.Status, detail)
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if problems {
		return errHubProblems
	}
	return nil
}

// runDownloads lists model downloads, cancelled ones included.
func runDownloads(ctx context.Context, args []string, stdout, logOut io.Writer) error {
	if len(args) != 0 {
		return errors.New("kullanım: baz-server downloads")
	}
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}
	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()
	rows, err := dbgen.New(pool).ListDownloads(ctx, true)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "KİMLİK\tMODEL\tSÜRÜM\tDURUM\tİLERLEME\tHATA")
	for _, d := range rows {
		msg := ""
		if d.Error != nil {
			msg = *d.Error
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.1f%%\t%s\n", d.ID, d.ModelKey, d.Version, d.Status,
			float64(d.BytesDone)*100/float64(d.BytesTotal), msg)
	}
	return tw.Flush()
}
