// Package system implements health and system-information endpoints.
package system

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
)

// Health status values.
const (
	StatusOK       = "ok"
	StatusDegraded = "degraded"
	StatusDown     = "down"
	StatusFail     = "fail"
)

const defaultCheckTimeout = 2 * time.Second

// Check is a dependency health check (database, Redis, AI engine, ...).
// A failing Critical check makes the service "down" (HTTP 503); a failing
// non-critical check makes it "degraded" (HTTP 200).
type Check struct {
	Name     string
	Critical bool
	Run      func(ctx context.Context) error
}

// CheckResult is the outcome of one check.
type CheckResult struct {
	Name      string  `json:"name"`
	Status    string  `json:"status"`
	Critical  bool    `json:"critical"`
	LatencyMS float64 `json:"latency_ms"`
	Error     string  `json:"error,omitempty"`
}

// Health is the health report returned by GET /system/health.
type Health struct {
	Status        string        `json:"status"`
	Service       string        `json:"service"`
	Version       string        `json:"version"`
	Commit        string        `json:"commit"`
	StartedAt     time.Time     `json:"started_at"`
	UptimeSeconds int64         `json:"uptime_seconds"`
	Checks        []CheckResult `json:"checks"`
}

// HTTPStatus maps the overall status to an HTTP status code.
func (h Health) HTTPStatus() int {
	if h.Status == StatusDown {
		return http.StatusServiceUnavailable
	}
	return http.StatusOK
}

// Service evaluates system health.
type Service struct {
	version      string
	commit       string
	startedAt    time.Time
	checks       []Check
	checkTimeout time.Duration
	now          func() time.Time
	logger       *slog.Logger
}

// WithLogger sets the logger that receives full check error details.
func (s *Service) WithLogger(l *slog.Logger) *Service {
	s.logger = l
	return s
}

// NewService creates a health service. Checks run concurrently on each call.
func NewService(version, commit string, startedAt time.Time, checks ...Check) *Service {
	return &Service{
		version:      version,
		commit:       commit,
		startedAt:    startedAt,
		checks:       checks,
		checkTimeout: defaultCheckTimeout,
		now:          time.Now,
		logger:       slog.New(slog.DiscardHandler),
	}
}

// Health runs all checks and aggregates the result.
func (s *Service) Health(ctx context.Context) Health {
	results := make([]CheckResult, len(s.checks))
	var wg sync.WaitGroup
	for i, c := range s.checks {
		wg.Go(func() {
			results[i] = s.runCheck(ctx, c)
		})
	}
	wg.Wait()

	status := StatusOK
	for _, r := range results {
		if r.Status != StatusFail {
			continue
		}
		if r.Critical {
			status = StatusDown
			break
		}
		status = StatusDegraded
	}

	now := s.now()
	return Health{
		Status:        status,
		Service:       "baz-api",
		Version:       s.version,
		Commit:        s.commit,
		StartedAt:     s.startedAt.UTC(),
		UptimeSeconds: int64(now.Sub(s.startedAt).Seconds()),
		Checks:        results,
	}
}

func (s *Service) runCheck(ctx context.Context, c Check) CheckResult {
	ctx, cancel := context.WithTimeout(ctx, s.checkTimeout)
	defer cancel()

	start := s.now()
	err := c.Run(ctx)
	result := CheckResult{
		Name:      c.Name,
		Status:    StatusOK,
		Critical:  c.Critical,
		LatencyMS: float64(s.now().Sub(start).Microseconds()) / 1000,
	}
	if err != nil {
		result.Status = StatusFail
		// The response only carries a generic reason: driver errors can contain
		// user names, database names and addresses. Details go to the log.
		result.Error = string(apigen.CheckErrorFailed)
		if errors.Is(err, context.DeadlineExceeded) {
			result.Error = string(apigen.CheckErrorTimeout)
		}
		s.logger.WarnContext(ctx, "sağlık kontrolü başarısız",
			slog.String("check", c.Name), slog.Bool("critical", c.Critical), slog.Any("error", err))
	}
	return result
}
