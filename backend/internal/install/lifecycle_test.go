package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbtest"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

const testRev = "0123456789abcdef0123456789abcdef01234567"

// fakeCommander answers uv and the smoke test without running anything.
type fakeCommander struct {
	mu        sync.Mutex
	calls     []Command
	syncExit  int
	syncErr   string
	syncBlock chan struct{} // uv sync waits on it (or ctx) when set
	smokeOut  string
	smokeExit int
}

func (f *fakeCommander) Run(ctx context.Context, c Command) (Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, c)
	syncExit, syncErr, block, smokeOut, smokeExit := f.syncExit, f.syncErr, f.syncBlock, f.smokeOut, f.smokeExit
	f.mu.Unlock()
	switch {
	case len(c.Args) > 0 && c.Args[0] == "sync":
		if block != nil {
			select {
			case <-block:
			case <-ctx.Done():
				return Result{}, ctx.Err()
			}
		}
		if syncExit != 0 {
			return Result{ExitCode: syncExit, Stderr: []byte("Resolved 62 packages\nerror: " + syncErr + "\n")}, nil
		}
		env := envValue(c.Env, "UV_PROJECT_ENVIRONMENT")
		if err := os.MkdirAll(filepath.Join(env, "bin"), 0o750); err != nil {
			return Result{}, err
		}
		return Result{Stderr: []byte("Installed 62 packages\n")}, os.WriteFile(filepath.Join(env, "bin", "python"), []byte("#!fake"), 0o600)
	case len(c.Args) > 0 && c.Args[0] == "pip":
		return Result{Stdout: []byte(`[{"name":"torch","version":"2.15.0"},{"name":"transformers","version":"5.27.1"}]`)}, nil
	default: // smoke
		if smokeOut == "" {
			smokeOut = `{"ok":true,"python":"3.12.13","packages":{"torch":"2.15.0"},"devices":{"mps":true,"cuda":false},` +
				`"checks":[{"name":"imports","ok":true,"detail":"torch 2.15.0"}]}`
		}
		return Result{Stdout: []byte("bir uyarı satırı\n" + smokeOut + "\n"), ExitCode: smokeExit}, nil
	}
}

func (f *fakeCommander) find(arg0 string) (Command, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if len(c.Args) > 0 && c.Args[0] == arg0 {
			return c, true
		}
	}
	return Command{}, false
}

func envValue(env []string, key string) string {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			return v
		}
	}
	return ""
}

type fakeQueue struct {
	mu    sync.Mutex
	calls [][2]any
	err   error
}

func (q *fakeQueue) EnqueueInstall(_ context.Context, id uuid.UUID, attempt int32) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = append(q.calls, [2]any{id, attempt})
	return q.err
}

type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	q        *dbgen.Queries
	root     storage.Root
	runtimes string
	cmd      *fakeCommander
	queue    *fakeQueue
	svc      *Service
	runner   *Runner
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, pool: dbtest.Migrated(t), cmd: &fakeCommander{}, queue: &fakeQueue{}}
	e.q = dbgen.New(e.pool)
	root, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e.root = root
	e.runtimes = t.TempDir()
	e.addRuntime("test-rt")
	e.svc = NewService(e.q, e.queue, root, e.runtimes, nil, nil)
	e.runner = NewRunner(e.q, root, Options{UV: "/usr/bin/uv-fake", RuntimesDir: e.runtimes, Commander: e.cmd, Heartbeat: 20 * time.Millisecond})
	return e
}

func (e *env) addRuntime(name string) {
	dir := filepath.Join(e.runtimes, name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		e.t.Fatal(err)
	}
	for _, f := range runtimeFiles {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("# test\n"), 0o600); err != nil {
			e.t.Fatal(err)
		}
	}
}

// seed creates an active model/version with runtime and, when status is not
// empty, a download with that status (verified when completed and verified).
func (e *env) seed(key, runtime, status string, verified bool) (uuid.UUID, string) {
	e.t.Helper()
	ctx := context.Background()
	var modelID, versionID uuid.UUID
	err := e.pool.QueryRow(ctx, `
		INSERT INTO models (model_key, name, provider, task, description, license_id, license_name, license_url,
		                    license_commercial_use, license_source, catalog_file, content_hash)
		VALUES ($1, $1, 'Test', 'stt', '{"tr":"t","en":"t"}', 'MIT', 'MIT', 'https://example.com', 'allowed', '{}',
		        $1 || '.yaml', repeat('a', 64))
		RETURNING id`, key).Scan(&modelID)
	if err != nil {
		e.t.Fatal(err)
	}
	files := `[{"path":"config.json","size_bytes":2},{"path":"weights/model.bin","size_bytes":4}]`
	err = e.pool.QueryRow(ctx, `
		INSERT INTO model_versions (model_id, version, source_type, source_repository, source_revision, files,
		                            download_size_bytes, languages, devices, runtime)
		VALUES ($1, 'v1', 'huggingface', 'org/'||$2, $3, $4, 6, '[{"code":"tr","support":"official"}]', '{}', $5)
		RETURNING id`, modelID, key, testRev, files, runtime).Scan(&versionID)
	if err != nil {
		e.t.Fatal(err)
	}
	if status == "" {
		return uuid.Nil, ""
	}
	dlID := uuid.Must(uuid.NewV7())
	dir := storage.DirDownloads + "/" + dlID.String()
	finished, verifiedAt := "NULL", "NULL"
	done := 0
	if status == "completed" {
		finished, done = "now()", 6
		if verified {
			verifiedAt = "now()"
		}
	}
	_, err = e.pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO model_downloads (id, model_version_id, status, source_repository, source_revision, files,
		                             storage_dir, bytes_total, bytes_done, finished_at, verified_at)
		VALUES ($1, $2, $3, 'org/x', $4, $5, $6, 6, %d, %s, %s)`, done, finished, verifiedAt),
		dlID, versionID, status, testRev, files, dir)
	if err != nil {
		e.t.Fatal(err)
	}
	abs, _ := e.root.Join(dir)
	for path, body := range map[string]string{"config.json": "{}", "weights/model.bin": "abcd", ".lock": ""} {
		p := filepath.Join(abs, path)
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			e.t.Fatal(err)
		}
	}
	return dlID, abs
}

func (e *env) get(id uuid.UUID) dbgen.ModelInstallationsView {
	e.t.Helper()
	i, err := e.q.GetInstallation(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return i
}

func (e *env) abs(rel string) string {
	p, err := e.root.Join(rel)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestInstallCompletesMovesFilesAndCanBeRemoved(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dlID, dlDir := e.seed("model-a", "test-rt", "completed", true)

	inst, err := e.svc.Start(ctx, "model-a", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if inst.Status != StatusPending || inst.DownloadID == nil || *inst.DownloadID != dlID || inst.Runtime != "test-rt" {
		t.Fatalf("yeni kurulum: %+v", inst)
	}
	if _, err := e.svc.Start(ctx, "model-a", "v1"); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("ikinci kurulum: %v", err)
	}
	// Kurulumun kaynağı olan indirme silinemez ve yeniden doğrulanamaz.
	if _, err := e.q.DeleteDownload(ctx, dlID); err == nil {
		t.Fatal("kaynak indirme silindi")
	}
	if _, err := e.q.VerifyDownloadAgain(ctx, dlID); err == nil {
		t.Fatal("kaynak indirme yeniden doğrulamaya alındı")
	}

	if err := e.runner.Run(ctx, inst.ID, 1); err != nil {
		t.Fatal(err)
	}
	got := e.get(inst.ID)
	if got.Status != StatusInstalled || !got.InstalledAt.Valid || got.DownloadID != nil || got.Phase != nil ||
		got.PythonVersion == nil || *got.PythonVersion != "3.12.13" || got.Error != nil {
		t.Fatalf("kurulan: %+v", got)
	}
	api := ToAPI(got)
	if api.Packages == nil || len(*api.Packages) != 2 || api.SmokeTest == nil || !api.SmokeTest.Ok ||
		api.SmokeTest.Devices == nil || !(*api.SmokeTest.Devices)["mps"] {
		t.Fatalf("API biçimi: %+v", api)
	}
	// Dosyalar taşındı, indirme kaydı silindi, manifest yazıldı.
	modelDir, envDir := e.abs(got.ModelDir), e.abs(got.EnvDir)
	if exists(dlDir) || !exists(filepath.Join(modelDir, "weights/model.bin")) || exists(filepath.Join(modelDir, ".lock")) {
		t.Fatal("dosyalar taşınmadı")
	}
	if _, err := e.q.GetDownload(ctx, dlID); err == nil {
		t.Fatal("indirme kaydı kaldı")
	}
	var m Manifest
	data, err := os.ReadFile(filepath.Join(modelDir, ManifestFile))
	if err != nil || json.Unmarshal(data, &m) != nil || m.ModelKey != "model-a" || m.Python != filepath.Join(envDir, "bin", "python") ||
		m.Runtime != "test-rt" || m.SourceRevision != testRev || m.ModelDir != modelDir {
		t.Fatalf("manifest: %s %v", data, err)
	}
	// Komutlar: kilitten kurulum, ortam yönlendirmesi; duman testi ağsız ve yalıtılmış.
	sync, _ := e.cmd.find("sync")
	if !slices.Contains(sync.Args, "--frozen") || envValue(sync.Env, "UV_PROJECT_ENVIRONMENT") != envDir || sync.Name != "/usr/bin/uv-fake" ||
		!slices.Contains(sync.Args, filepath.Join(e.runtimes, "test-rt")) {
		t.Fatalf("uv sync: %+v", sync.Args)
	}
	var smoke Command
	for _, c := range e.cmd.calls {
		if c.Name == filepath.Join(envDir, "bin", "python") {
			smoke = c
		}
	}
	if envValue(smoke.Env, "HF_HUB_OFFLINE") != "1" || smoke.Args[0] != "-I" || smoke.Args[2] != dlDir || envValue(smoke.Env, "VIRTUAL_ENV") != "" {
		t.Fatalf("duman testi: %+v", smoke)
	}
	if log, err := os.ReadFile(e.abs("logs/install-" + inst.ID.String() + ".log")); err != nil || !strings.Contains(string(log), "Installed 62 packages") {
		t.Fatalf("kurulum günlüğü: %v", err)
	}

	// Kurulu sürüm yeniden indirilemez/kurulamaz; kaldırılabilir.
	if _, err := e.svc.Retry(ctx, inst.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("kurulanı yeniden dene: %v", err)
	}
	if err := e.svc.Remove(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	if exists(modelDir) || exists(envDir) {
		t.Fatal("kaldırılan kurulumun dosyaları kaldı")
	}
	if _, err := e.svc.Get(ctx, inst.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("kaldırılan: %v", err)
	}
	if err := e.svc.Remove(ctx, inst.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("olmayanı kaldır: %v", err)
	}
	// Kaldırınca sürümün ne indirmesi ne kurulumu var: yeniden kurmak için yeniden indirilmeli.
	if _, err := e.svc.Start(ctx, "model-a", "v1"); !errors.Is(err, ErrNotDownloaded) {
		t.Fatalf("kaldırıldıktan sonra kur: %v", err)
	}
}

func TestInstallStartPreconditions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.seed("no-dl", "test-rt", "", false)
	e.seed("paused", "test-rt", "paused", false)
	e.seed("unverified", "test-rt", "completed", false)
	e.seed("bad-rt", "olmayan", "completed", true)
	for key, want := range map[string]error{
		"no-dl": ErrNotDownloaded, "paused": ErrNotDownloaded, "unverified": ErrNotDownloaded,
		"bad-rt": ErrRuntimeMissing, "yok": ErrTargetNotFound,
	} {
		if _, err := e.svc.Start(ctx, key, "v1"); !errors.Is(err, want) {
			t.Errorf("%s: %v, beklenen %v", key, err, want)
		}
	}
	if list, _ := e.svc.List(ctx); len(list) != 0 {
		t.Fatalf("başarısız başlatmalar kayıt açtı: %d", len(list))
	}
	for _, bad := range []string{"", "../x", "a/b", "."} {
		if _, err := RuntimeDir(e.runtimes, bad); !errors.Is(err, ErrRuntimeMissing) {
			t.Errorf("runtime %q kabul edildi", bad)
		}
	}
}

func TestInstallFailuresKeepDownloadAndRetry(t *testing.T) {
	t.Run("uv sync başarısız: neden kaydedilir, dosyalar yerinde, yeniden denenince kurulur", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		dlID, dlDir := e.seed("model-b", "test-rt", "completed", true)
		e.cmd.syncExit, e.cmd.syncErr = 1, "No solution found when resolving dependencies"
		inst, _ := e.svc.Start(ctx, "model-b", "v1")
		if err := e.runner.Run(ctx, inst.ID, 1); err != nil {
			t.Fatal(err)
		}
		got := e.get(inst.ID)
		if got.Status != StatusFailed || got.Error == nil || !strings.Contains(*got.Error, "uv sync çıkış kodu 1") ||
			!strings.Contains(*got.Error, "No solution found") || got.Phase == nil || *got.Phase != PhaseEnvironment {
			t.Fatalf("başarısız: %+v", got)
		}
		if !exists(filepath.Join(dlDir, "weights/model.bin")) || got.DownloadID == nil || *got.DownloadID != dlID {
			t.Fatal("başarısız kurulum indirmeye dokundu")
		}
		e.cmd.syncExit = 0
		r, err := e.svc.Retry(ctx, inst.ID)
		if err != nil || r.Attempt != 2 || r.Status != StatusPending || r.Error != nil {
			t.Fatalf("yeniden dene: %+v %v", r, err)
		}
		if err := e.runner.Run(ctx, inst.ID, 1); err != nil || e.get(inst.ID).Status != StatusPending {
			t.Fatalf("eski deneme çalıştı: %v", err)
		}
		if err := e.runner.Run(ctx, inst.ID, 2); err != nil {
			t.Fatal(err)
		}
		if s := e.get(inst.ID).Status; s != StatusInstalled {
			t.Fatalf("yeniden deneme: %s", s)
		}
	})

	t.Run("duman testi geçmedi: kontrolün nedeni ve sonuç kaydedilir", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		_, dlDir := e.seed("model-c", "test-rt", "completed", true)
		e.cmd.smokeOut = `{"ok":false,"python":"3.12.13","checks":[{"name":"imports","ok":true,"detail":"ok"},` +
			`{"name":"config","ok":false,"detail":"OSError: config.json okunamadı"}]}`
		e.cmd.smokeExit = 1
		inst, _ := e.svc.Start(ctx, "model-c", "v1")
		_ = e.runner.Run(ctx, inst.ID, 1)
		got := e.get(inst.ID)
		if got.Status != StatusFailed || !strings.Contains(*got.Error, "config: OSError: config.json okunamadı") ||
			strings.Contains(*got.Error, "imports") {
			t.Fatalf("duman testi: %+v", got)
		}
		api := ToAPI(got)
		if api.SmokeTest == nil || api.SmokeTest.Ok || len(api.SmokeTest.Checks) != 2 || api.Packages == nil {
			t.Fatalf("kayıtlı sonuç: %+v", api.SmokeTest)
		}
		if !exists(filepath.Join(dlDir, "config.json")) {
			t.Fatal("dosyalar taşındı")
		}
		// Başarısız kurulum kaldırılabilir; indirme yerinde kalır.
		if err := e.svc.Remove(ctx, inst.ID); err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(dlDir, "config.json")) {
			t.Fatal("başarısız kurulumu kaldırmak indirmeyi sildi")
		}
		if _, err := e.svc.Start(ctx, "model-c", "v1"); err != nil {
			t.Fatalf("kaldırıldıktan sonra yeniden kur: %v", err)
		}
	})

	t.Run("okunamayan duman testi çıktısı ve uv yok", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		e.seed("model-d", "test-rt", "completed", true)
		e.cmd.smokeOut = "Traceback (most recent call last): ..."
		inst, _ := e.svc.Start(ctx, "model-d", "v1")
		_ = e.runner.Run(ctx, inst.ID, 1)
		if got := e.get(inst.ID); got.Status != StatusFailed || !strings.Contains(*got.Error, "duman testinin çıktısı okunamadı") {
			t.Fatalf("okunamayan çıktı: %+v", got)
		}

		e.seed("model-e", "test-rt", "completed", true)
		e.runner.opt.UV = ""
		inst2, _ := e.svc.Start(ctx, "model-e", "v1")
		_ = e.runner.Run(ctx, inst2.ID, 1)
		if got := e.get(inst2.ID); got.Status != StatusFailed || !strings.Contains(*got.Error, "uv bulunamadı") {
			t.Fatalf("uv yok: %+v", got)
		}
	})

	t.Run("kuyruk erişilemez: kayıt başarısız, yeniden denenebilir", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		e.seed("model-f", "test-rt", "completed", true)
		e.queue.err = errors.New("redis yok")
		if _, err := e.svc.Start(ctx, "model-f", "v1"); !errors.Is(err, ErrQueueUnavailable) {
			t.Fatalf("hata: %v", err)
		}
		list, _ := e.svc.List(ctx)
		if len(list) != 1 || list[0].Status != StatusFailed {
			t.Fatalf("kayıt: %+v", list)
		}
		e.queue.err = nil
		if _, err := e.svc.Retry(ctx, list[0].ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestInstallShutdownAndResumeAfterMove(t *testing.T) {
	e := newEnv(t)
	dlID, dlDir := e.seed("model-g", "test-rt", "completed", true)
	inst, _ := e.svc.Start(context.Background(), "model-g", "v1")

	// Kapanış uv sync sırasında: bağlam hatası döner, kayıt "kuruluyor"da kalır.
	e.cmd.syncBlock = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.runner.Run(ctx, inst.ID, 1) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := e.cmd.find("sync"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("uv sync çağrılmadı")
		}
		time.Sleep(5 * time.Millisecond)
	}
	before := e.get(inst.ID).UpdatedAt
	time.Sleep(80 * time.Millisecond) // canlılık sinyali updated_at'i yeniler
	if !e.get(inst.ID).UpdatedAt.After(before) {
		t.Error("canlılık sinyali yazılmadı")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("kapanış: %v", err)
	}
	if s := e.get(inst.ID).Status; s != StatusInstalling {
		t.Fatalf("kapanışta durum: %s", s)
	}

	// Önceki deneme dosyaları taşımış ama kaydı yazamamış olsun: yeniden başlayan görev tamamlar.
	e.cmd.syncBlock = nil
	got := e.get(inst.ID)
	if err := os.MkdirAll(filepath.Dir(e.abs(got.ModelDir)), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dlDir, e.abs(got.ModelDir)); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(context.Background(), inst.ID, 1); err != nil {
		t.Fatal(err)
	}
	if s := e.get(inst.ID).Status; s != StatusInstalled {
		t.Fatalf("taşınmış dosyalarla: %s %v", s, e.get(inst.ID).Error)
	}
	if _, err := e.q.GetDownload(context.Background(), dlID); err == nil {
		t.Fatal("indirme kaydı kaldı")
	}
}

func TestRecoverInstallations(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.seed("model-h", "test-rt", "completed", true)
	e.seed("model-i", "test-rt", "completed", true)
	e.seed("model-j", "test-rt", "completed", true)
	orphan, _ := e.svc.Start(ctx, "model-h", "v1")
	pending, _ := e.svc.Start(ctx, "model-i", "v1")
	removing, _ := e.svc.Start(ctx, "model-j", "v1")
	if err := e.runner.Run(ctx, removing.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.q.BeginRemoveInstallation(ctx, removing.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `ALTER TABLE model_installations DISABLE TRIGGER model_installations_set_updated_at;
		UPDATE model_installations SET status = 'installing', updated_at = now() - interval '10 minutes' WHERE id = '`+orphan.ID.String()+`';
		ALTER TABLE model_installations ENABLE TRIGGER model_installations_set_updated_at;`); err != nil {
		t.Fatal(err)
	}
	q := &fakeQueue{}
	if err := Recover(ctx, e.q, e.root, q, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if o := e.get(orphan.ID); o.Status != StatusFailed || o.Error == nil {
		t.Fatalf("sahipsiz: %+v", o)
	}
	if len(q.calls) != 1 || q.calls[0][0] != pending.ID {
		t.Fatalf("yeniden kuyruğa alınan: %v", q.calls)
	}
	if _, err := e.q.GetInstallation(ctx, removing.ID); err == nil {
		t.Fatal("yarıda kalan kaldırma bitirilmedi")
	}
	if exists(e.abs(storage.DirInstalled + "/" + removing.ID.String())) {
		t.Fatal("yarıda kalan kaldırmanın dosyaları kaldı")
	}
}

// TestInstallWithRealUV builds a real environment with uv: a runtime without
// dependencies (no network) and a stdlib smoke test.
func TestInstallWithRealUV(t *testing.T) {
	uv, err := exec.LookPath("uv")
	if err != nil {
		t.Skip("uv yok")
	}
	e := newEnv(t)
	ctx := context.Background()
	rt := filepath.Join(e.runtimes, "real-rt")
	if err := os.MkdirAll(rt, 0o750); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pyproject.toml": "[project]\nname = \"baz-runtime-real\"\nversion = \"1.0.0\"\nrequires-python = \">=3.10\"\ndependencies = []\n\n[tool.uv]\npackage = false\n",
		"smoke.py": "import json, os, platform, sys\n" +
			"d = sys.argv[1]\n" +
			"ok = os.path.isfile(os.path.join(d, 'config.json')) and os.environ.get('HF_HUB_OFFLINE') == '1'\n" +
			"print('uyarı')\n" +
			"print(json.dumps({'ok': ok, 'python': platform.python_version(), 'checks': [{'name': 'files', 'ok': ok, 'detail': d}]}))\n" +
			"sys.exit(0 if ok else 1)\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(rt, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lock := exec.CommandContext(ctx, uv, "lock", "--offline", "--project", rt) //nolint:gosec // test
	lock.Env = uvEnv(t.TempDir())
	if out, err := lock.CombinedOutput(); err != nil {
		t.Skipf("uv lock çevrimdışı çalışmadı (yerel Python yok olabilir): %s", out)
	}
	e.seed("model-real", "real-rt", "completed", true)
	e.runner.opt.Commander = OSCommander{}
	e.runner.opt.UV = uv
	inst, err := e.svc.Start(ctx, "model-real", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(ctx, inst.ID, 1); err != nil {
		t.Fatal(err)
	}
	got := e.get(inst.ID)
	if got.Status != StatusInstalled || got.PythonVersion == nil {
		t.Fatalf("gerçek uv: %+v, hata %v", got, deref(got.Error))
	}
	if !exists(filepath.Join(e.abs(got.EnvDir), "pyvenv.cfg")) {
		t.Fatal("venv kurulmadı")
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// failingComplete makes CompleteInstallation fail as a lost database would.
type failingComplete struct{ Store }

func (failingComplete) CompleteInstallation(context.Context, dbgen.CompleteInstallationParams) (uuid.UUID, error) {
	return uuid.Nil, errors.New("veritabanı bağlantısı koptu")
}

func TestInstallMovesFilesBackWhenRecordFails(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, dlDir := e.seed("model-k", "test-rt", "completed", true)
	inst, _ := e.svc.Start(ctx, "model-k", "v1")
	r := NewRunner(failingComplete{e.q}, e.root, e.runner.opt)
	if err := r.Run(ctx, inst.ID, 1); err != nil {
		t.Fatal(err)
	}
	got := e.get(inst.ID)
	if got.Status != StatusFailed || !strings.Contains(deref(got.Error), "bağlantısı koptu") {
		t.Fatalf("durum: %+v", got)
	}
	if !exists(filepath.Join(dlDir, "weights/model.bin")) || exists(e.abs(got.ModelDir)) {
		t.Fatal("dosyalar indirme dizinine geri taşınmadı")
	}
	// Geri taşınan dosyalarla yeniden deneme kurar.
	if _, err := e.svc.Retry(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.runner.Run(ctx, inst.ID, 2); err != nil || e.get(inst.ID).Status != StatusInstalled {
		t.Fatalf("yeniden deneme: %v %+v", err, e.get(inst.ID))
	}
}
