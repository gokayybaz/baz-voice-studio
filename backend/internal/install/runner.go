// Package install turns a verified download into an installed model
// (ADR-030): an isolated uv virtual environment built from the runtime's
// lock file, a smoke test run inside it without network, then the model
// files are moved next to a manifest the engine reads.
package install

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

// Installation statuses (model_installations.status).
const (
	StatusPending    = "pending"
	StatusInstalling = "installing"
	StatusInstalled  = "installed"
	StatusFailed     = "failed"
	StatusRemoving   = "removing"
)

// Installation phases while installing.
const (
	PhaseEnvironment = "environment"
	PhaseSmoke       = "smoke"
	PhaseFinalize    = "finalize"
)

// Files every runtime directory must have.
var runtimeFiles = []string{"pyproject.toml", "uv.lock", "smoke.py"}

// ManifestFile is written next to the model files for the engine (02.08).
const ManifestFile = "manifest.json"

// Store is the part of *dbgen.Queries the runner needs.
type Store interface {
	GetInstallation(ctx context.Context, id uuid.UUID) (dbgen.ModelInstallationsView, error)
	GetInstallationSource(ctx context.Context, id uuid.UUID) (string, error)
	StartInstallation(ctx context.Context, arg dbgen.StartInstallationParams) (uuid.UUID, error)
	SetInstallationPhase(ctx context.Context, arg dbgen.SetInstallationPhaseParams) (uuid.UUID, error)
	RecordInstallationEnvironment(ctx context.Context, arg dbgen.RecordInstallationEnvironmentParams) error
	CompleteInstallation(ctx context.Context, arg dbgen.CompleteInstallationParams) (uuid.UUID, error)
	FailInstallation(ctx context.Context, arg dbgen.FailInstallationParams) (uuid.UUID, error)
}

// Options configure a Runner. Zero values take the defaults.
type Options struct {
	// UV is the uv executable. Empty: installation fails with a clear reason.
	UV string
	// RuntimesDir holds one directory per runtime (registry/runtimes).
	RuntimesDir string
	Commander   Commander
	Notify      func(ctx context.Context, id uuid.UUID)
	Logger      *slog.Logger

	Heartbeat    time.Duration // liveness write; default 15 s
	SyncTimeout  time.Duration // uv sync; default 30 min
	SmokeTimeout time.Duration // smoke test; default 5 min
}

// Runner executes installations. Safe for concurrent use.
type Runner struct {
	store Store
	root  storage.Root
	opt   Options
}

// NewRunner creates a runner working under root.
func NewRunner(store Store, root storage.Root, opt Options) *Runner {
	if opt.Commander == nil {
		opt.Commander = OSCommander{}
	}
	if opt.Notify == nil {
		opt.Notify = func(context.Context, uuid.UUID) {}
	}
	if opt.Logger == nil {
		opt.Logger = slog.New(slog.DiscardHandler)
	}
	if opt.Heartbeat <= 0 {
		opt.Heartbeat = 15 * time.Second
	}
	if opt.SyncTimeout <= 0 {
		opt.SyncTimeout = 30 * time.Minute
	}
	if opt.SmokeTimeout <= 0 {
		opt.SmokeTimeout = 5 * time.Minute
	}
	return &Runner{store: store, root: root, opt: opt}
}

var errStopped = errors.New("kurulum durumu başka bir süreçte değişti")

// Run installs one attempt. It returns nil when the installation completed,
// failed (recorded on the row) or was superseded; the context error when ctx
// ends (worker shutdown): the row stays "installing" and the requeued task
// starts over (uv sync is idempotent; moved files are found in place).
func (r *Runner) Run(ctx context.Context, id uuid.UUID, attempt int32) error {
	if _, err := r.store.StartInstallation(ctx, dbgen.StartInstallationParams{ID: id, Attempt: attempt}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	r.opt.Notify(ctx, id)
	inst, err := r.store.GetInstallation(ctx, id)
	if err != nil {
		return err
	}
	logger := r.opt.Logger.With(slog.String("installation_id", id.String()), slog.String("model", inst.ModelKey),
		slog.String("version", inst.Version), slog.String("runtime", inst.Runtime))
	logger.InfoContext(ctx, "model kurulumu başladı")
	start := time.Now()
	err = r.install(ctx, inst, attempt, logger)
	switch {
	case err == nil:
		logger.InfoContext(ctx, "model kuruldu", slog.Duration("took", time.Since(start).Round(time.Second)))
	case errors.Is(err, errStopped):
	case ctx.Err() != nil:
		return ctx.Err()
	default:
		msg := err.Error()
		if len(msg) > 1000 {
			msg = msg[:1000]
		}
		logger.WarnContext(ctx, "model kurulamadı", slog.Any("error", err))
		if _, ferr := r.store.FailInstallation(ctx, dbgen.FailInstallationParams{ID: id, Attempt: attempt, Error: &msg}); ferr != nil && !errors.Is(ferr, pgx.ErrNoRows) {
			return ferr
		}
	}
	r.opt.Notify(ctx, id)
	return nil
}

func (r *Runner) install(ctx context.Context, inst dbgen.ModelInstallationsView, attempt int32, logger *slog.Logger) error {
	if r.opt.UV == "" {
		return errors.New("uv bulunamadı: model ortamları uv ile kurulur. uv'yi kurun (https://docs.astral.sh/uv/) ya da BAZ_UV_PATH ile yolunu verin")
	}
	runtimeDir, err := RuntimeDir(r.opt.RuntimesDir, inst.Runtime)
	if err != nil {
		return err
	}
	envDir, err := r.root.Join(inst.EnvDir)
	if err != nil {
		return err
	}
	modelDir, err := r.root.Join(inst.ModelDir)
	if err != nil {
		return err
	}
	srcDir, err := r.sourceDir(ctx, inst, modelDir)
	if err != nil {
		return err
	}

	// Liveness: Recover fails "installing" rows whose updated_at is stale.
	var phase atomic.Pointer[string]
	setPhase := func(p string) error {
		phase.Store(&p)
		_, err := r.store.SetInstallationPhase(ctx, dbgen.SetInstallationPhaseParams{ID: inst.ID, Attempt: attempt, Phase: &p})
		if errors.Is(err, pgx.ErrNoRows) {
			return errStopped
		}
		if err == nil {
			r.opt.Notify(ctx, inst.ID)
		}
		return err
	}
	beatCtx, stopBeat := context.WithCancel(ctx)
	defer stopBeat()
	go func() {
		t := time.NewTicker(r.opt.Heartbeat)
		defer t.Stop()
		for {
			select {
			case <-beatCtx.Done():
				return
			case <-t.C:
				if p := phase.Load(); p != nil {
					_, _ = r.store.SetInstallationPhase(beatCtx, dbgen.SetInstallationPhaseParams{ID: inst.ID, Attempt: attempt, Phase: p})
				}
			}
		}
	}()

	logPath, err := r.root.Join(storage.DirLogs, "install-"+inst.ID.String()+".log")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o750); err != nil {
		return err
	}

	// 1. Environment from the lock file.
	if err := setPhase(PhaseEnvironment); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(envDir), 0o750); err != nil {
		return err
	}
	res, err := r.opt.Commander.Run(ctx, Command{
		Name:    r.opt.UV,
		Args:    []string{"sync", "--frozen", "--no-dev", "--no-install-project", "--project", runtimeDir},
		Env:     uvEnv(envDir),
		Timeout: r.opt.SyncTimeout,
	})
	appendLog(logPath, fmt.Sprintf("uv sync (deneme %d)", attempt), res)
	if err != nil {
		return commandError(ctx, "Python ortamı kurulamadı", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("python ortamı kurulamadı (uv sync çıkış kodu %d): %s", res.ExitCode, tail(res.Stderr))
	}
	python := filepath.Join(envDir, "bin", "python")
	res, err = r.opt.Commander.Run(ctx, Command{
		Name:    r.opt.UV,
		Args:    []string{"pip", "list", "--format", "json", "--python", python},
		Env:     uvEnv(envDir),
		Timeout: time.Minute,
	})
	if err != nil {
		return commandError(ctx, "Kurulan paketler listelenemedi", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("kurulan paketler listelenemedi (çıkış kodu %d): %s", res.ExitCode, tail(res.Stderr))
	}
	packages, err := parsePackages(res.Stdout)
	if err != nil {
		return err
	}

	// 2. Smoke test inside the environment, offline.
	if err := setPhase(PhaseSmoke); err != nil {
		return err
	}
	res, err = r.opt.Commander.Run(ctx, Command{
		Name:    python,
		Args:    []string{"-I", filepath.Join(runtimeDir, "smoke.py"), srcDir},
		Env:     smokeEnv(),
		Timeout: r.opt.SmokeTimeout,
	})
	appendLog(logPath, "duman testi", res)
	if err != nil {
		return commandError(ctx, "Duman testi çalıştırılamadı", err)
	}
	smoke, raw, perr := parseSmoke(res.Stdout)
	rec := dbgen.RecordInstallationEnvironmentParams{ID: inst.ID, Attempt: attempt, Packages: packages}
	if perr == nil {
		rec.SmokeTest = raw
		if smoke.Python != "" {
			rec.PythonVersion = &smoke.Python
		}
	}
	if err := r.store.RecordInstallationEnvironment(ctx, rec); err != nil {
		return err
	}
	if perr != nil {
		return fmt.Errorf("duman testinin çıktısı okunamadı (çıkış kodu %d): %s", res.ExitCode, tail(res.Stderr))
	}
	if !smoke.OK || res.ExitCode != 0 {
		return fmt.Errorf("duman testi geçmedi: %s", smoke.failures())
	}

	// 3. Move the files and record the result.
	if err := setPhase(PhaseFinalize); err != nil {
		return err
	}
	moved := false
	if srcDir != modelDir {
		if err := os.MkdirAll(filepath.Dir(modelDir), 0o750); err != nil {
			return err
		}
		if err := os.Rename(srcDir, modelDir); err != nil {
			return fmt.Errorf("model dosyaları kurulum dizinine taşınamadı: %w", err)
		}
		moved = true
	}
	_ = os.Remove(filepath.Join(modelDir, ".lock")) // the download's lock file
	if err := writeManifest(modelDir, inst, envDir); err != nil {
		return err
	}
	if _, err := r.store.CompleteInstallation(ctx, dbgen.CompleteInstallationParams{ID: inst.ID, Attempt: attempt}); err != nil {
		if moved {
			if rerr := os.Rename(modelDir, srcDir); rerr != nil {
				logger.ErrorContext(ctx, "model dosyaları geri taşınamadı", slog.Any("error", rerr))
			}
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return errStopped
		}
		return err
	}
	logger.InfoContext(ctx, "model ortamı hazır", slog.Int("packages", len(smoke.Packages)), slog.Any("devices", smoke.Devices))
	return nil
}

// sourceDir is where the model files are now: the download's directory, or
// the installation directory when an earlier attempt already moved them.
func (r *Runner) sourceDir(ctx context.Context, inst dbgen.ModelInstallationsView, modelDir string) (string, error) {
	rel, err := r.store.GetInstallationSource(ctx, inst.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if err == nil {
		dir, err := r.root.Join(rel)
		if err != nil {
			return "", err
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, nil
		}
	}
	if st, err := os.Stat(modelDir); err == nil && st.IsDir() {
		return modelDir, nil
	}
	return "", errors.New("indirilen model dosyaları bulunamadı; indirmeyi silip yeniden indirin")
}

// RuntimeDir returns the directory of a runtime and checks it is complete.
func RuntimeDir(runtimesDir, runtime string) (string, error) {
	if runtimesDir == "" || runtime == "" || strings.ContainsAny(runtime, `/\.`) {
		return "", fmt.Errorf("%w: %q", ErrRuntimeMissing, runtime)
	}
	dir := filepath.Join(runtimesDir, runtime)
	for _, f := range runtimeFiles {
		if st, err := os.Stat(filepath.Join(dir, f)); err != nil || !st.Mode().IsRegular() {
			return "", fmt.Errorf("%w: %s/%s yok", ErrRuntimeMissing, runtime, f)
		}
	}
	return dir, nil
}

// uvEnv is the process environment for uv: the user's (uv needs HOME and
// its cache), with anything that would redirect the environment removed.
func uvEnv(envDir string) []string {
	out := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "VIRTUAL_ENV", "UV_PROJECT_ENVIRONMENT", "PYTHONPATH", "PYTHONHOME", "CONDA_PREFIX":
			continue
		}
		out = append(out, kv)
	}
	return append(out, "UV_PROJECT_ENVIRONMENT="+envDir, "UV_NO_PROGRESS=1", "NO_COLOR=1")
}

// smokeEnv is a minimal environment: no user Python settings, Hugging Face
// libraries forced offline.
func smokeEnv() []string {
	out := []string{"HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1", "HF_DATASETS_OFFLINE=1", "PYTHONDONTWRITEBYTECODE=1"}
	for _, k := range []string{"PATH", "HOME", "TMPDIR", "LANG"} {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func commandError(ctx context.Context, what string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s: süre aşıldı", strings.ToLower(what[:1])+what[1:])
	}
	return fmt.Errorf("%s: %w", strings.ToLower(what[:1])+what[1:], err)
}

// tail returns the last meaningful lines of a command's error output.
func tail(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var keep []string
	for i := len(lines) - 1; i >= 0 && len(keep) < 8; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			keep = append([]string{l}, keep...)
		}
	}
	s := strings.Join(keep, " · ")
	if len(s) > 600 {
		s = "…" + s[len(s)-600:]
	}
	if s == "" {
		return "çıktı yok"
	}
	return s
}

func appendLog(path, title string, res Result) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // path from storage.Root.Join
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "=== %s — %s (çıkış kodu %d)\n", time.Now().Format(time.RFC3339), title, res.ExitCode)
	_, _ = f.Write(res.Stdout)
	_, _ = f.Write(res.Stderr)
	_, _ = f.WriteString("\n")
}

// Package is one installed Python distribution.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func parsePackages(out []byte) ([]byte, error) {
	var pkgs []Package
	if err := json.Unmarshal(bytes.TrimSpace(out), &pkgs); err != nil {
		return nil, fmt.Errorf("kurulan paket listesi okunamadı: %w", err)
	}
	for _, p := range pkgs {
		if p.Name == "" || p.Version == "" {
			return nil, errors.New("kurulan paket listesi eksik")
		}
	}
	return json.Marshal(pkgs)
}

// SmokeResult is the JSON object a runtime's smoke.py prints last.
type SmokeResult struct {
	OK       bool              `json:"ok"`
	Python   string            `json:"python"`
	Packages map[string]string `json:"packages,omitempty"`
	Devices  map[string]bool   `json:"devices,omitempty"`
	Checks   []SmokeCheck      `json:"checks"`
}

// SmokeCheck is one smoke test step.
type SmokeCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

func (s SmokeResult) failures() string {
	var out []string
	for _, c := range s.Checks {
		if !c.OK {
			out = append(out, c.Name+": "+c.Detail)
		}
	}
	if len(out) == 0 {
		return "betik başarısız çıktı"
	}
	return strings.Join(out, " · ")
}

// parseSmoke reads the last stdout line as the result; libraries may print
// warnings before it.
func parseSmoke(out []byte) (SmokeResult, []byte, error) {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	last := []byte(strings.TrimSpace(lines[len(lines)-1]))
	var s SmokeResult
	if err := json.Unmarshal(last, &s); err != nil || s.Checks == nil {
		return s, nil, errors.New("geçersiz duman testi çıktısı")
	}
	raw, err := json.Marshal(s)
	return s, raw, err
}

// Manifest describes an installed model for the engine.
type Manifest struct {
	Schema         int             `json:"schema"`
	InstallationID uuid.UUID       `json:"installation_id"`
	ModelKey       string          `json:"model_key"`
	Version        string          `json:"version"`
	Runtime        string          `json:"runtime"`
	SourceRevision string          `json:"source_revision"`
	Files          json.RawMessage `json:"files"`
	// Python is the environment's interpreter (absolute).
	Python string `json:"python"`
	// Environment and ModelDir are absolute paths.
	Environment string    `json:"environment"`
	ModelDir    string    `json:"model_dir"`
	WrittenAt   time.Time `json:"written_at"`
}

func writeManifest(modelDir string, inst dbgen.ModelInstallationsView, envDir string) error {
	m := Manifest{
		Schema: 1, InstallationID: inst.ID, ModelKey: inst.ModelKey, Version: inst.Version,
		Runtime: inst.Runtime, SourceRevision: inst.SourceRevision, Files: inst.Files,
		Python: filepath.Join(envDir, "bin", "python"), Environment: envDir, ModelDir: modelDir,
		WrittenAt: time.Now().UTC(),
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(modelDir, ManifestFile+".tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(modelDir, ManifestFile))
}
