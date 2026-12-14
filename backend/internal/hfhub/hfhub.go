// Package hfhub reads public model metadata from the Hugging Face Hub API.
// The data enriches and cross-checks the curated catalog; it never replaces
// it (ADR-008, ADR-027). No token is sent: only public metadata is read.
package hfhub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultEndpoint is the public Hub. BAZ_HF_ENDPOINT overrides it (mirrors, tests).
const DefaultEndpoint = "https://huggingface.co"

// maxResponseBytes bounds a metadata response; real ones are tens of KB.
const maxResponseBytes = 8 << 20

// Errors a caller can act on. Anything else is a transient failure.
var (
	// ErrRepositoryUnavailable: the repository does not exist or is private.
	// The Hub answers both with 401 and does not say which.
	ErrRepositoryUnavailable = errors.New("depo bulunamadı ya da herkese açık değil")
	// ErrRevisionNotFound: the repository exists but the pinned commit does not.
	ErrRevisionNotFound = errors.New("katalogdaki revizyon depoda yok")
)

// File is one file of a revision. SHA256 is set for LFS files only.
type File struct {
	Path   string
	Size   int64
	SHA256 string
}

// Revision is the metadata of one repository revision.
type Revision struct {
	SHA          string
	Gated        string // none, auto, manual
	Private      bool
	Disabled     bool
	Downloads    *int64
	Likes        *int64
	LastModified *time.Time
	PipelineTag  string
	LibraryName  string
	License      string // model card "license" field, lower case (e.g. mit, other)
	Files        []File
}

// Client calls the Hub API.
type Client struct {
	endpoint  string
	http      *http.Client
	userAgent string
}

// New creates a client. An empty endpoint means DefaultEndpoint.
func New(endpoint, version string, httpClient *http.Client) (*Client, error) {
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("BAZ_HF_ENDPOINT geçersiz: %q", endpoint)
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{
		endpoint:  strings.TrimRight(endpoint, "/"),
		http:      httpClient,
		userAgent: "baz-voice-studio/" + version,
	}, nil
}

// apiRevision is the subset of /api/models/{repo}/revision/{rev}?blobs=true we read.
type apiRevision struct {
	SHA          string          `json:"sha"`
	Private      bool            `json:"private"`
	Disabled     bool            `json:"disabled"`
	Gated        json.RawMessage `json:"gated"` // false | "auto" | "manual"
	Downloads    *int64          `json:"downloads"`
	Likes        *int64          `json:"likes"`
	LastModified *time.Time      `json:"lastModified"`
	PipelineTag  string          `json:"pipeline_tag"`
	LibraryName  string          `json:"library_name"`
	CardData     struct {
		License json.RawMessage `json:"license"` // string or list
	} `json:"cardData"`
	Siblings []struct {
		RFilename string `json:"rfilename"`
		Size      *int64 `json:"size"`
		LFS       *struct {
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"lfs"`
	} `json:"siblings"`
}

// Revision fetches the metadata of repo (owner/name) at a commit.
func (c *Client) Revision(ctx context.Context, repo, revision string) (Revision, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return Revision{}, fmt.Errorf("depo adı owner/name biçiminde olmalı: %q", repo)
	}
	u := fmt.Sprintf("%s/api/models/%s/%s/revision/%s?blobs=true",
		c.endpoint, url.PathEscape(owner), url.PathEscape(name), url.PathEscape(revision))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Revision{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return Revision{}, fmt.Errorf("hub'a ulaşılamadı: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotFound && resp.Header.Get("X-Error-Code") == "RevisionNotFound":
		return Revision{}, ErrRevisionNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound:
		// Olmayan ve özel depolar aynı yanıtı alır (401); bazı aynalar 404 döner.
		return Revision{}, ErrRepositoryUnavailable
	case resp.StatusCode != http.StatusOK:
		msg := resp.Header.Get("X-Error-Message")
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return Revision{}, fmt.Errorf("hub HTTP %d: %s", resp.StatusCode, msg)
	}

	var raw apiRevision
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes))
	if err := dec.Decode(&raw); err != nil {
		return Revision{}, fmt.Errorf("hub yanıtı çözümlenemedi: %w", err)
	}
	return convert(raw, revision)
}

func convert(raw apiRevision, requested string) (Revision, error) {
	if raw.SHA != requested {
		// İstenen commit dışında bir şeyin karşılaştırılması yanlış sonuç verirdi.
		return Revision{}, fmt.Errorf("hub başka bir revizyon döndürdü: %q", raw.SHA)
	}
	rev := Revision{
		SHA:          raw.SHA,
		Private:      raw.Private,
		Disabled:     raw.Disabled,
		Downloads:    raw.Downloads,
		Likes:        raw.Likes,
		LastModified: raw.LastModified,
		PipelineTag:  raw.PipelineTag,
		LibraryName:  raw.LibraryName,
		License:      parseLicense(raw.CardData.License),
		Gated:        parseGated(raw.Gated),
		Files:        make([]File, 0, len(raw.Siblings)),
	}
	for _, s := range raw.Siblings {
		f := File{Path: s.RFilename, Size: -1}
		if s.Size != nil {
			f.Size = *s.Size
		}
		if s.LFS != nil {
			f.SHA256 = strings.ToLower(s.LFS.SHA256)
			if f.Size < 0 {
				f.Size = s.LFS.Size
			}
		}
		rev.Files = append(rev.Files, f)
	}
	return rev, nil
}

func parseGated(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil && (s == "auto" || s == "manual") {
		return s
	}
	return "none"
}

func parseLicense(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.ToLower(strings.TrimSpace(s))
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return strings.ToLower(strings.Join(list, ","))
	}
	return ""
}
