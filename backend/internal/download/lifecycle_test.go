package download

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbtest"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

type fakeQueue struct {
	mu    sync.Mutex
	calls [][2]any
	err   error
}

func (q *fakeQueue) EnqueueDownload(_ context.Context, id uuid.UUID, attempt int32) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls = append(q.calls, [2]any{id, attempt})
	return q.err
}

func (q *fakeQueue) last() (uuid.UUID, int32) {
	q.mu.Lock()
	defer q.mu.Unlock()
	c := q.calls[len(q.calls)-1]
	return c[0].(uuid.UUID), c[1].(int32)
}

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	q      *dbgen.Queries
	hub    *fakeHub
	root   storage.Root
	queue  *fakeQueue
	svc    *Service
	runner *Runner
	notes  sync.Map // download id → count
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, pool: dbtest.Migrated(t), hub: newFakeHub(t), queue: &fakeQueue{}}
	e.q = dbgen.New(e.pool)
	root, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e.root = root
	notify := func(_ context.Context, id uuid.UUID) {
		v, _ := e.notes.LoadOrStore(id, new(atomic.Int64))
		v.(*atomic.Int64).Add(1)
	}
	e.svc = NewService(e.q, e.queue, root, notify, nil)
	e.runner = NewRunner(e.q, root, Options{
		Endpoint: e.hub.srv.URL, UserAgent: "test", Notify: notify,
		ProgressInterval: 30 * time.Millisecond, StallTimeout: 300 * time.Millisecond,
		Backoff: func(int) time.Duration { return 0 },
	})
	return e
}

// seed inserts an active model with one version whose files the fake Hub serves.
func (e *env) seed(key, version string, sizes map[string]int) map[string][]byte {
	e.t.Helper()
	repo := "org/" + key
	var files []File
	contents := map[string][]byte{}
	for path, size := range sizes {
		contents[path] = e.hub.add(repo, testRev, path, size)
		files = append(files, File{Path: path, SizeBytes: int64(size)})
	}
	filesJSON, _ := json.Marshal(files)
	var total int64
	for _, f := range files {
		total += f.SizeBytes
	}
	ctx := context.Background()
	var modelID uuid.UUID
	err := e.pool.QueryRow(ctx, `
		INSERT INTO models (model_key, name, provider, task, description, license_id, license_name, license_url,
		                    license_commercial_use, license_source, catalog_file, content_hash)
		VALUES ($1, $1, 'Test', 'tts', '{"tr":"t","en":"t"}', 'MIT', 'MIT', 'https://example.com', 'allowed', '{}',
		        $1 || '.yaml', repeat('a', 64))
		ON CONFLICT (model_key) DO UPDATE SET name = excluded.name
		RETURNING id`, key).Scan(&modelID)
	if err != nil {
		e.t.Fatal(err)
	}
	_, err = e.pool.Exec(ctx, `
		INSERT INTO model_versions (model_id, version, source_type, source_repository, source_revision, files,
		                            download_size_bytes, languages, devices, runtime)
		VALUES ($1, $2, 'huggingface', $3, $4, $5, $6, '[{"code":"tr","support":"official"}]', '{}', 'test')`,
		modelID, version, repo, testRev, filesJSON, total)
	if err != nil {
		e.t.Fatal(err)
	}
	return contents
}

func (e *env) get(id uuid.UUID) dbgen.ModelDownloadsView {
	e.t.Helper()
	d, err := e.q.GetDownload(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

func (e *env) path(d dbgen.ModelDownloadsView, rel string) string {
	p, err := e.root.Join(d.StorageDir, rel)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// runAsync runs one attempt in the background and returns a wait function.
func (e *env) runAsync(id uuid.UUID, attempt int32) func() error {
	done := make(chan error, 1)
	go func() { done <- e.runner.Run(context.Background(), id, attempt) }()
	return func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			e.t.Fatal("indirme 10 sn içinde dönmedi")
			return nil
		}
	}
}

func (e *env) waitFor(id uuid.UUID, cond func(dbgen.ModelDownloadsView) bool) dbgen.ModelDownloadsView {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if d := e.get(id); cond(d) {
			return d
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("koşul gerçekleşmedi: %+v", e.get(id))
	return dbgen.ModelDownloadsView{}
}

func TestDownloadCompletesAndCanBeDeleted(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	contents := e.seed("model-a", "v1", map[string]int{"config.json": 300, "weights/model.bin": 200_000})

	d, err := e.svc.Start(ctx, "model-a", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusPending || d.BytesTotal != 200_300 || d.Attempt != 1 {
		t.Fatalf("yeni indirme: %+v", d)
	}
	if id, attempt := e.queue.last(); id != d.ID || attempt != 1 {
		t.Fatalf("kuyruğa eklenen: %v %d", id, attempt)
	}
	if _, err := e.svc.Start(ctx, "model-a", "v1"); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("ikinci indirme: %v", err)
	}
	if _, err := e.svc.Start(ctx, "model-a", "v9"); !errors.Is(err, ErrTargetNotFound) {
		t.Fatalf("olmayan sürüm: %v", err)
	}

	if err := e.runner.Run(ctx, d.ID, 1); err != nil {
		t.Fatal(err)
	}
	d = e.get(d.ID)
	if d.Status != StatusCompleted || d.BytesDone != d.BytesTotal || !d.FinishedAt.Valid || d.Error != nil {
		t.Fatalf("tamamlanan indirme: %+v", d)
	}
	for path, want := range contents {
		if got, _ := os.ReadFile(e.path(d, path)); !bytes.Equal(got, want) {
			t.Fatalf("%s içeriği farklı", path)
		}
	}
	if api := ToAPI(d); api.FilesTotal != 2 || api.SpeedBps != nil || api.FinishedAt == nil || api.ModelKey != "model-a" {
		t.Fatalf("API biçimi: %+v", api)
	}
	if n, _ := e.notes.Load(d.ID); n == nil || n.(*atomic.Int64).Load() < 2 {
		t.Fatal("durum değişiklikleri bildirilmedi")
	}

	// Tamamlanmış indirme duraklatılamaz ve iptal edilemez; silinebilir.
	if _, err := e.svc.Pause(ctx, d.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("tamamlanmışı duraklat: %v", err)
	}
	if _, err := e.svc.Cancel(ctx, d.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("tamamlanmışı iptal: %v", err)
	}
	dir := e.path(d, "config.json")
	if err := e.svc.Delete(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(dir)); !os.IsNotExist(err) {
		t.Fatal("silinen indirmenin dosyaları kaldı")
	}
	if _, err := e.svc.Get(ctx, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("silinen indirme: %v", err)
	}
	if _, err := e.svc.Pause(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("olmayan indirme: %v", err)
	}
	// Silindikten sonra yeniden indirilebilir.
	if _, err := e.svc.Start(ctx, "model-a", "v1"); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadPauseResumeContinuesFromPartialFile(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	contents := e.seed("model-b", "v1", map[string]int{"model.bin": 400_000})
	e.hub.chunk, e.hub.chunkDelay = 16_000, 15*time.Millisecond

	d, err := e.svc.Start(ctx, "model-b", "v1")
	if err != nil {
		t.Fatal(err)
	}
	wait := e.runAsync(d.ID, 1)
	running := e.waitFor(d.ID, func(d dbgen.ModelDownloadsView) bool { return d.BytesDone > 50_000 })
	if running.Status != StatusDownloading || running.SpeedBps == nil || *running.SpeedBps <= 0 || running.CurrentFile == nil || *running.CurrentFile != "model.bin" {
		t.Fatalf("süren indirme: %+v", running)
	}

	if _, err := e.svc.Pause(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	paused := e.get(d.ID)
	part, err := os.Stat(e.path(d, "model.bin") + PartSuffix)
	if paused.Status != StatusPaused || err != nil || part.Size() == 0 || part.Size() >= 400_000 || paused.BytesDone != part.Size() {
		t.Fatalf("duraklatılan: %+v, part %v %v", paused, part, err)
	}
	// Eski deneme artık bir şey yapmaz.
	if _, err := e.svc.Pause(ctx, d.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("duraklatılmışı yeniden duraklat: %v", err)
	}

	resumed, err := e.svc.Resume(ctx, d.ID)
	if err != nil || resumed.Status != StatusPending || resumed.Attempt != 2 {
		t.Fatalf("devam: %+v %v", resumed, err)
	}
	if err := e.runner.Run(ctx, d.ID, 1); err != nil || e.get(d.ID).Status != StatusPending {
		t.Fatalf("eski deneme yeni denemenin yerine geçti: %v %+v", err, e.get(d.ID))
	}
	e.hub.set(func(h *fakeHub) { h.chunk = 0 })
	before := len(e.hub.requests())
	if err := e.runner.Run(ctx, d.ID, 2); err != nil {
		t.Fatal(err)
	}
	reqs := e.hub.requests()[before:]
	if len(reqs) != 1 || reqs[0] == "" {
		t.Fatalf("devam eden indirme Range kullanmadı: %q", reqs)
	}
	if got, _ := os.ReadFile(e.path(d, "model.bin")); !bytes.Equal(got, contents["model.bin"]) {
		t.Fatal("devam ettirilen dosya bozuk")
	}
	if e.get(d.ID).Status != StatusCompleted {
		t.Fatalf("durum: %+v", e.get(d.ID))
	}
}

func TestDownloadCancelRemovesFiles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.seed("model-c", "v1", map[string]int{"model.bin": 400_000})
	e.hub.chunk, e.hub.chunkDelay = 16_000, 15*time.Millisecond

	d, err := e.svc.Start(ctx, "model-c", "v1")
	if err != nil {
		t.Fatal(err)
	}
	wait := e.runAsync(d.ID, 1)
	e.waitFor(d.ID, func(d dbgen.ModelDownloadsView) bool { return d.BytesDone > 30_000 })
	cancelled, err := e.svc.Cancel(ctx, d.ID)
	if err != nil || cancelled.Status != StatusCancelled || !cancelled.FinishedAt.Valid {
		t.Fatalf("iptal: %+v %v", cancelled, err)
	}
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	dir, _ := e.root.Join(d.StorageDir)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("iptal edilen indirmenin dizini kaldı: %v", err)
	}
	if _, err := e.svc.Resume(ctx, d.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("iptal edileni devam ettir: %v", err)
	}
	// İptal edilen geçmişte kalır, yeni indirme başlatılabilir.
	if list, _ := e.svc.List(ctx, false); len(list) != 0 {
		t.Fatalf("iptal edilen varsayılan listede: %d", len(list))
	}
	if list, _ := e.svc.List(ctx, true); len(list) != 1 {
		t.Fatalf("geçmiş: %d", len(list))
	}
	if _, err := e.svc.Start(ctx, "model-c", "v1"); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadFailures(t *testing.T) {
	t.Run("Hub'daki boyut katalogdan farklı: başarısız, devam ettirilebilir", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		e.seed("model-d", "v1", map[string]int{"model.bin": 1000})
		e.hub.add("org/model-d", testRev, "model.bin", 1200) // Hub'da başka boyut
		d, _ := e.svc.Start(ctx, "model-d", "v1")
		if err := e.runner.Run(ctx, d.ID, 1); err != nil {
			t.Fatal(err)
		}
		d = e.get(d.ID)
		if d.Status != StatusFailed || d.Error == nil || !bytes.Contains([]byte(*d.Error), []byte("boyut uyuşmuyor")) {
			t.Fatalf("başarısız: %+v", d)
		}
		if len(e.hub.requests()) != 1 {
			t.Fatalf("kalıcı hata yeniden denendi: %d istek", len(e.hub.requests()))
		}
		if r, err := e.svc.Resume(ctx, d.ID); err != nil || r.Status != StatusPending || r.Error != nil {
			t.Fatalf("başarısızı devam ettir: %+v %v", r, err)
		}
	})

	t.Run("geçici hata ve duran bağlantı yeniden denenir", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		e.seed("model-e", "v1", map[string]int{"model.bin": 5000})
		e.hub.failNext = 1
		e.hub.stallOnce = 0
		d, _ := e.svc.Start(ctx, "model-e", "v1")
		if err := e.runner.Run(ctx, d.ID, 1); err != nil {
			t.Fatal(err)
		}
		if s := e.get(d.ID).Status; s != StatusCompleted || len(e.hub.requests()) != 2 {
			t.Fatalf("durum %s, %d istek", s, len(e.hub.requests()))
		}

		e.seed("model-e", "v2", map[string]int{"model.bin": 5000})
		e.hub.stallOnce = 5 * time.Second
		d2, _ := e.svc.Start(ctx, "model-e", "v2")
		start := time.Now()
		if err := e.runner.Run(ctx, d2.ID, 1); err != nil {
			t.Fatal(err)
		}
		if s := e.get(d2.ID).Status; s != StatusCompleted || time.Since(start) > 3*time.Second {
			t.Fatalf("duran bağlantı: durum %s, süre %s", s, time.Since(start))
		}
	})

	t.Run("yetersiz disk alanı", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		e.runner.opt.FreeBytes = func() (uint64, error) { return 1000, nil }
		e.seed("model-f", "v1", map[string]int{"model.bin": 5000})
		d, _ := e.svc.Start(ctx, "model-f", "v1")
		if err := e.runner.Run(ctx, d.ID, 1); err != nil {
			t.Fatal(err)
		}
		d = e.get(d.ID)
		if d.Status != StatusFailed || !bytes.Contains([]byte(*d.Error), []byte("yetersiz disk alanı")) || len(e.hub.requests()) != 0 {
			t.Fatalf("disk kontrolü: %+v", d)
		}
	})

	t.Run("kuyruk erişilemez: kayıt başarısız olur, devam ettirilebilir", func(t *testing.T) {
		e := newEnv(t)
		ctx := context.Background()
		e.seed("model-g", "v1", map[string]int{"model.bin": 100})
		e.queue.err = errors.New("redis yok")
		if _, err := e.svc.Start(ctx, "model-g", "v1"); !errors.Is(err, ErrQueueUnavailable) {
			t.Fatalf("hata: %v", err)
		}
		list, _ := e.svc.List(ctx, false)
		if len(list) != 1 || list[0].Status != StatusFailed || list[0].Error == nil {
			t.Fatalf("kayıt: %+v", list)
		}
		e.queue.err = nil
		if _, err := e.svc.Resume(ctx, list[0].ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRecoverPausesOrphansAndRequeuesPending(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.seed("model-h", "v1", map[string]int{"model.bin": 100})
	e.seed("model-i", "v1", map[string]int{"model.bin": 100})
	orphan, _ := e.svc.Start(ctx, "model-h", "v1")
	pending, _ := e.svc.Start(ctx, "model-i", "v1")
	if _, err := e.pool.Exec(ctx, `UPDATE model_downloads SET status = 'downloading', started_at = now() WHERE id = $1`, orphan.ID); err != nil {
		t.Fatal(err)
	}
	// Taze bir "süren" indirme dokunulmaz.
	q := &fakeQueue{}
	if err := Recover(ctx, e.q, q, testLogger()); err != nil {
		t.Fatal(err)
	}
	if e.get(orphan.ID).Status != StatusDownloading {
		t.Fatal("canlı olabilecek indirme duraklatıldı")
	}
	if _, err := e.pool.Exec(ctx, `ALTER TABLE model_downloads DISABLE TRIGGER model_downloads_set_updated_at;
		UPDATE model_downloads SET updated_at = now() - interval '10 minutes' WHERE id = '`+orphan.ID.String()+`';
		ALTER TABLE model_downloads ENABLE TRIGGER model_downloads_set_updated_at;`); err != nil {
		t.Fatal(err)
	}
	q = &fakeQueue{}
	if err := Recover(ctx, e.q, q, testLogger()); err != nil {
		t.Fatal(err)
	}
	o := e.get(orphan.ID)
	if o.Status != StatusPaused || o.Error == nil {
		t.Fatalf("sahipsiz indirme: %+v", o)
	}
	if len(q.calls) != 1 || q.calls[0][0] != pending.ID {
		t.Fatalf("yeniden kuyruğa alınan: %v", q.calls)
	}
}
