package api

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

const (
	openSubtitlesDefaultBaseURL  = "https://api.opensubtitles.com"
	openSubtitlesUserAgent       = "WalacTV v1.0"
	openSubtitlesRequestTimeout  = 10 * time.Second
	openSubtitlesMaxSearchBody   = 2 << 20
	openSubtitlesMaxLinkBody     = 64 << 10
	openSubtitlesMaxFileBytes    = 2 << 20
	openSubtitlesMaxVTTBytes     = 2 << 20
	openSubtitlesSearchPerPage   = 100
	openSubtitlesMaxCandidates   = 100
	openSubtitlesMaxCues         = 8192
	openSubtitlesMaxCueBytes     = 16 << 10
	openSubtitlesTokenLifetime   = 20 * time.Hour
	externalSubtitleSearchTTL    = 2 * time.Minute
	externalSubtitleMaxLanguages = 12
	openSubtitlesCacheTTL        = 6 * time.Hour
	openSubtitlesCacheMaxEntries = 64
	openSubtitlesCacheMaxBytes   = 16 << 20
)

var (
	errOpenSubtitlesDisabled         = errors.New("opensubtitles disabled")
	errOpenSubtitlesUnavailable      = errors.New("opensubtitles unavailable")
	errOpenSubtitlesAuth             = errors.New("opensubtitles authentication failed")
	errOpenSubtitlesQuota            = errors.New("opensubtitles quota exceeded")
	errOpenSubtitlesNotConnected     = errors.New("opensubtitles account not connected")
	errOpenSubtitlesKeyRequired      = errors.New("opensubtitles api key required")
	errOpenSubtitlesStoreUnavailable = errors.New("opensubtitles account store unavailable")
	errExternalSubtitleInvalid       = errors.New("invalid external subtitle")
)

var (
	assOverridePattern   = regexp.MustCompile(`\{\\[^}]*\}`)
	subtitleBlankLineGap = regexp.MustCompile(`\n[ \t]*\n`)
)

type externalSubtitleCandidate struct {
	FileID          int64
	Label           string
	Language        string
	DownloadCount   int
	Forced          bool
	HearingImpaired bool
}

type externalSubtitleCandidateView struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	Language        string `json:"language"`
	DownloadCount   int    `json:"downloadCount,omitempty"`
	Forced          bool   `json:"forced,omitempty"`
	HearingImpaired bool   `json:"hearingImpaired,omitempty"`
}

type externalSubtitleSearchResponse struct {
	Status  string                          `json:"status"`
	Results []externalSubtitleCandidateView `json:"results"`
}

type externalSubtitleDownloadResponse struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Language string `json:"language"`
	CueCount int    `json:"cueCount"`
	VTT      string `json:"vtt"`
}

type openSubtitlesIdentity struct {
	Kind    string
	Title   string
	IMDbID  string
	TMDBID  int64
	Year    int
	Season  int
	Episode int
}

type openSubtitlesSearchRaw struct {
	Data []struct {
		Attributes struct {
			Language        string `json:"language"`
			DownloadCount   int    `json:"download_count"`
			HearingImpaired bool   `json:"hearing_impaired"`
			ForeignParts    bool   `json:"foreign_parts_only"`
			Release         string `json:"release"`
			FeatureDetails  struct {
				Title string `json:"title"`
			} `json:"feature_details"`
			Files []struct {
				FileID   int64  `json:"file_id"`
				FileName string `json:"file_name"`
			} `json:"files"`
		} `json:"attributes"`
	} `json:"data"`
}

type openSubtitlesDownloadLinkRaw struct {
	Link     string `json:"link"`
	FileName string `json:"file_name"`
}

type openSubtitlesCachedSubtitle struct {
	response   externalSubtitleDownloadResponse
	candidates []externalSubtitleCandidate
	storedAt   time.Time
	size       int
}

type openSubtitlesService struct {
	client *http.Client
	now    func() time.Time

	mu         sync.Mutex
	baseURL    string
	cache      map[string]openSubtitlesCachedSubtitle
	cacheBytes int
}

func newOpenSubtitlesService(cfg Config) *openSubtitlesService {
	base := strings.TrimRight(strings.TrimSpace(cfg.OpenSubtitlesBaseURL), "/")
	if parsed, err := url.Parse(base); err != nil || parsed.Scheme == "" || parsed.Host == "" {
		base = openSubtitlesDefaultBaseURL
	}
	transport := http.DefaultTransport
	if cfg.HTTPClient != nil && cfg.HTTPClient.Transport != nil {
		transport = cfg.HTTPClient.Transport
	}
	service := &openSubtitlesService{
		baseURL: base,
		now:     time.Now,
		cache:   map[string]openSubtitlesCachedSubtitle{},
	}
	service.client = &http.Client{
		Transport: transport,
		Timeout:   openSubtitlesRequestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 || !service.allowedURL(req.URL) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	return service
}

func (s *openSubtitlesService) currentBaseURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.baseURL
}

func (s *openSubtitlesService) verifyAPIKey(ctx context.Context, apiKey string) error {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return errOpenSubtitlesKeyRequired
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.currentBaseURL(), "/")+"/api/v1/infos/formats", nil)
	if err != nil {
		return errOpenSubtitlesUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Api-Key", apiKey)
	req.Header.Set("User-Agent", openSubtitlesUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return errOpenSubtitlesUnavailable
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errOpenSubtitlesAuth
	}
	return openSubtitlesStatusError(resp.StatusCode)
}

func (s *openSubtitlesService) allowedURL(u *url.URL) bool {
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	base, err := url.Parse(s.currentBaseURL())
	if err == nil && strings.EqualFold(u.Scheme, base.Scheme) && strings.EqualFold(u.Host, base.Host) {
		return true
	}
	if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "opensubtitles.com" || strings.HasSuffix(host, ".opensubtitles.com") || host == "opensubtitles.org" || strings.HasSuffix(host, ".opensubtitles.org")
}

func (s *openSubtitlesService) cacheGet(key string) (externalSubtitleDownloadResponse, []externalSubtitleCandidate, bool) {
	if key == "" {
		return externalSubtitleDownloadResponse{}, nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.cache[key]
	if !ok {
		return externalSubtitleDownloadResponse{}, nil, false
	}
	if s.now().Sub(entry.storedAt) >= openSubtitlesCacheTTL {
		delete(s.cache, key)
		s.cacheBytes -= entry.size
		if s.cacheBytes < 0 {
			s.cacheBytes = 0
		}
		return externalSubtitleDownloadResponse{}, nil, false
	}
	candidates := append([]externalSubtitleCandidate(nil), entry.candidates...)
	return entry.response, candidates, true
}

func (s *openSubtitlesService) cachePut(key string, response externalSubtitleDownloadResponse, candidates []externalSubtitleCandidate) {
	if key == "" || response.VTT == "" || len(response.VTT) > openSubtitlesMaxVTTBytes {
		return
	}
	size := len(response.VTT) + len(response.Label) + len(response.Language) + 96
	for _, candidate := range candidates {
		size += len(candidate.Label) + len(candidate.Language) + 64
	}
	if size > openSubtitlesCacheMaxBytes {
		return
	}
	storedCandidates := append([]externalSubtitleCandidate(nil), candidates...)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if old, ok := s.cache[key]; ok {
		s.cacheBytes -= old.size
	}
	s.cache[key] = openSubtitlesCachedSubtitle{response: response, candidates: storedCandidates, storedAt: now, size: size}
	s.cacheBytes += size
	for cacheKey, entry := range s.cache {
		if now.Sub(entry.storedAt) >= openSubtitlesCacheTTL {
			delete(s.cache, cacheKey)
			s.cacheBytes -= entry.size
		}
	}
	for len(s.cache) > openSubtitlesCacheMaxEntries || s.cacheBytes > openSubtitlesCacheMaxBytes {
		oldestKey := ""
		var oldest time.Time
		for cacheKey, entry := range s.cache {
			if oldestKey == "" || entry.storedAt.Before(oldest) {
				oldestKey, oldest = cacheKey, entry.storedAt
			}
		}
		if oldestKey == "" {
			break
		}
		s.cacheBytes -= s.cache[oldestKey].size
		delete(s.cache, oldestKey)
	}
}

type openSubtitlesAccountStore interface {
	Connected(ctx context.Context, userID string) (bool, error)
	Save(ctx context.Context, userID string, apiKeyCiphertext []byte) error
	Load(ctx context.Context, userID string) (apiKeyCiphertext []byte, ok bool, err error)
	Delete(ctx context.Context, userID string) error
}

type postgresOpenSubtitlesAccountStore struct {
	db *pgxpool.Pool
}

func newPostgresOpenSubtitlesAccountStore(db *pgxpool.Pool) openSubtitlesAccountStore {
	return &postgresOpenSubtitlesAccountStore{db: db}
}

func (s *postgresOpenSubtitlesAccountStore) Connected(ctx context.Context, userID string) (bool, error) {
	if s == nil || s.db == nil {
		return false, errOpenSubtitlesStoreUnavailable
	}
	var connected bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM opensubtitles_accounts WHERE user_id=$1)`, userID).Scan(&connected); err != nil {
		return false, err
	}
	return connected, nil
}

func (s *postgresOpenSubtitlesAccountStore) Save(ctx context.Context, userID string, apiKeyCiphertext []byte) error {
	if s == nil || s.db == nil {
		return errOpenSubtitlesStoreUnavailable
	}
	_, err := s.db.Exec(ctx, `INSERT INTO opensubtitles_accounts(user_id,api_key_ciphertext,updated_at)
		VALUES($1,$2,now())
		ON CONFLICT (user_id) DO UPDATE SET api_key_ciphertext=EXCLUDED.api_key_ciphertext,updated_at=now()`,
		userID, apiKeyCiphertext)
	return err
}

func (s *postgresOpenSubtitlesAccountStore) Load(ctx context.Context, userID string) ([]byte, bool, error) {
	if s == nil || s.db == nil {
		return nil, false, errOpenSubtitlesStoreUnavailable
	}
	var apiKeyCiphertext []byte
	err := s.db.QueryRow(ctx, `SELECT api_key_ciphertext FROM opensubtitles_accounts WHERE user_id=$1`, userID).Scan(&apiKeyCiphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return apiKeyCiphertext, true, nil
}

func (s *postgresOpenSubtitlesAccountStore) Delete(ctx context.Context, userID string) error {
	if s == nil || s.db == nil {
		return errOpenSubtitlesStoreUnavailable
	}
	_, err := s.db.Exec(ctx, `DELETE FROM opensubtitles_accounts WHERE user_id=$1`, userID)
	return err
}

func openSubtitlesCredentialAAD(userID, field string) []byte {
	return []byte("walactv:opensubtitles:v1\x00" + userID + "\x00" + field)
}

func encryptOpenSubtitlesCredential(key []byte, userID, field string, value []byte) ([]byte, error) {
	if len(key) != 32 || userID == "" || field == "" {
		return nil, errOpenSubtitlesStoreUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errOpenSubtitlesStoreUnavailable
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errOpenSubtitlesStoreUnavailable
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, errOpenSubtitlesStoreUnavailable
	}
	return append(nonce, gcm.Seal(nil, nonce, value, openSubtitlesCredentialAAD(userID, field))...), nil
}

func decryptOpenSubtitlesCredential(key []byte, userID, field string, ciphertext []byte) ([]byte, error) {
	if len(key) != 32 || userID == "" || field == "" {
		return nil, errOpenSubtitlesStoreUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errOpenSubtitlesStoreUnavailable
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(ciphertext) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errOpenSubtitlesNotConnected
	}
	nonce, sealed := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, sealed, openSubtitlesCredentialAAD(userID, field))
	if err != nil {
		return nil, errOpenSubtitlesNotConnected
	}
	return plain, nil
}

func openSubtitlesIdentityCacheKey(identity openSubtitlesIdentity) string {
	kind := identity.Kind
	if kind != "episode" {
		kind = "movie"
	}
	parts := []string{kind}
	imdb := strings.ToLower(strings.TrimSpace(identity.IMDbID))
	tmdb := int64(0)
	if identity.TMDBID > 0 {
		tmdb = identity.TMDBID
	}
	if imdb != "" {
		parts = append(parts, "imdb:"+imdb)
	} else if tmdb > 0 {
		parts = append(parts, "tmdb:"+strconv.FormatInt(tmdb, 10))
	} else {
		parts = append(parts, "title:"+strings.ToLower(strings.TrimSpace(identity.Title)))
		if identity.Year > 0 {
			parts = append(parts, "year:"+strconv.Itoa(identity.Year))
		}
	}
	if kind == "episode" {
		parts = append(parts, "s:"+strconv.Itoa(identity.Season), "e:"+strconv.Itoa(identity.Episode))
	}
	return strings.Join(parts, "\x00")
}

func openSubtitlesCacheKey(userID string, identity openSubtitlesIdentity, language string) string {
	return userID + "\x00" + language + "\x00" + openSubtitlesIdentityCacheKey(identity)
}

func openSubtitlesStatusError(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return errOpenSubtitlesAuth
	case http.StatusNotAcceptable:
		return errOpenSubtitlesQuota
	default:
		return errOpenSubtitlesUnavailable
	}
}

func (s *openSubtitlesService) search(ctx context.Context, apiKey string, identity openSubtitlesIdentity, languages []string) ([]externalSubtitleCandidate, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errOpenSubtitlesKeyRequired
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	baseURL := s.currentBaseURL()
	query := buildOpenSubtitlesSearchQuery(identity, languages)
	endpoint, err := url.Parse(strings.TrimRight(baseURL, "/") + "/api/v1/subtitles")
	if err != nil {
		return nil, errOpenSubtitlesUnavailable
	}
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, errOpenSubtitlesUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Api-Key", apiKey)
	req.Header.Set("User-Agent", openSubtitlesUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, errOpenSubtitlesUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, openSubtitlesStatusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, openSubtitlesMaxSearchBody+1))
	if err != nil || len(raw) > openSubtitlesMaxSearchBody {
		return nil, errOpenSubtitlesUnavailable
	}
	var response openSubtitlesSearchRaw
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, errOpenSubtitlesUnavailable
	}
	candidates := make([]externalSubtitleCandidate, 0, openSubtitlesMaxCandidates)
	seen := map[int64]bool{}
	for _, item := range response.Data {
		if len(candidates) >= openSubtitlesMaxCandidates {
			break
		}
		attrs := item.Attributes
		if len(attrs.Files) == 0 {
			continue
		}
		language := normalizeSubtitleLanguageCode(attrs.Language)
		if language == "" {
			continue
		}
		release := sanitizeSubtitleLabel(attrs.Release)
		featureTitle := sanitizeSubtitleLabel(attrs.FeatureDetails.Title)
		for _, file := range attrs.Files {
			if len(candidates) >= openSubtitlesMaxCandidates {
				break
			}
			if file.FileID <= 0 || seen[file.FileID] {
				continue
			}
			fileName := sanitizeSubtitleLabel(file.FileName)
			label := release
			if label == "" {
				label = strings.TrimSuffix(fileName, filepath.Ext(fileName))
			}
			if label == "" {
				label = featureTitle
			}
			if label == "" {
				label = "Subtítulo"
			}
			label = truncateSubtitleRunes(label, 128)
			searchable := strings.ToLower(release + " " + fileName)
			forced := attrs.ForeignParts || strings.Contains(searchable, "forced") || strings.Contains(searchable, "forzad")
			seen[file.FileID] = true
			candidates = append(candidates, externalSubtitleCandidate{
				FileID:          file.FileID,
				Label:           label,
				Language:        language,
				DownloadCount:   attrs.DownloadCount,
				Forced:          forced,
				HearingImpaired: attrs.HearingImpaired,
			})
		}
	}
	sortExternalSubtitleCandidates(candidates)
	return candidates, nil
}

func sortExternalSubtitleCandidates(candidates []externalSubtitleCandidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].DownloadCount != candidates[j].DownloadCount {
			return candidates[i].DownloadCount > candidates[j].DownloadCount
		}
		if candidates[i].Language != candidates[j].Language {
			return candidates[i].Language < candidates[j].Language
		}
		if candidates[i].Label != candidates[j].Label {
			return candidates[i].Label < candidates[j].Label
		}
		return candidates[i].FileID < candidates[j].FileID
	})
}

func sortExternalSubtitleViews(results []externalSubtitleCandidateView) {
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].DownloadCount != results[j].DownloadCount {
			return results[i].DownloadCount > results[j].DownloadCount
		}
		if results[i].Language != results[j].Language {
			return results[i].Language < results[j].Language
		}
		if results[i].Label != results[j].Label {
			return results[i].Label < results[j].Label
		}
		return results[i].ID < results[j].ID
	})
}

func externalSubtitleCandidateMaps(candidates []externalSubtitleCandidate) (map[string]externalSubtitleCandidate, []externalSubtitleCandidateView, error) {
	stored := make(map[string]externalSubtitleCandidate, len(candidates))
	views := make([]externalSubtitleCandidateView, 0, len(candidates))
	for _, candidate := range candidates {
		opaque, err := randomToken(18)
		if err != nil {
			return nil, nil, err
		}
		stored[opaque] = candidate
		views = append(views, candidateView(opaque, candidate))
	}
	sortExternalSubtitleViews(views)
	return stored, views, nil
}

func (a *API) storePlaybackSubtitleCandidates(p *playback, id, userID string, stored map[string]externalSubtitleCandidate, languageKey string) bool {
	a.private.mu.Lock()
	defer a.private.mu.Unlock()
	if a.private.playbacks[id] != p || p.UserID != userID || p.Closing || time.Now().After(p.ExpiresAt) {
		return false
	}
	p.SubtitleCandidates = stored
	p.SubtitleLanguages = languageKey
	p.SubtitleCandidatesAt = time.Now()
	return true
}

func (s *openSubtitlesService) download(ctx context.Context, apiKey string, fileID int64) ([]byte, string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, "", errOpenSubtitlesKeyRequired
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	link, fileName, err := s.requestDownloadLink(ctx, apiKey, fileID)
	if err != nil {
		return nil, "", err
	}
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, "", errOpenSubtitlesUnavailable
	}
	baseURL := s.currentBaseURL()
	if base, parseErr := url.Parse(baseURL); parseErr == nil && !parsed.IsAbs() {
		parsed = base.ResolveReference(parsed)
	}
	if !s.allowedURL(parsed) {
		return nil, "", errOpenSubtitlesUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", errOpenSubtitlesUnavailable
	}
	req.Header.Set("Accept", "text/plain, application/octet-stream, */*")
	req.Header.Set("User-Agent", openSubtitlesUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", errOpenSubtitlesUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, "", errOpenSubtitlesUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, openSubtitlesMaxFileBytes+1))
	if err != nil || len(data) > openSubtitlesMaxFileBytes {
		return nil, "", errExternalSubtitleInvalid
	}
	return data, fileName, nil
}

func (s *openSubtitlesService) requestDownloadLink(ctx context.Context, apiKey string, fileID int64) (string, string, error) {
	baseURL := s.currentBaseURL()
	body, err := json.Marshal(map[string]int64{"file_id": fileID})
	if err != nil {
		return "", "", errOpenSubtitlesUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/v1/download", bytes.NewReader(body))
	if err != nil {
		return "", "", errOpenSubtitlesUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Api-Key", apiKey)
	req.Header.Set("User-Agent", openSubtitlesUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", errOpenSubtitlesUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", "", openSubtitlesStatusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, openSubtitlesMaxLinkBody+1))
	if err != nil || len(raw) > openSubtitlesMaxLinkBody {
		return "", "", errOpenSubtitlesUnavailable
	}
	var parsed openSubtitlesDownloadLinkRaw
	if err := json.Unmarshal(raw, &parsed); err != nil || strings.TrimSpace(parsed.Link) == "" {
		return "", "", errOpenSubtitlesUnavailable
	}
	return parsed.Link, sanitizeSubtitleLabel(parsed.FileName), nil
}

func buildOpenSubtitlesSearchQuery(identity openSubtitlesIdentity, languages []string) url.Values {
	query := url.Values{}
	if len(languages) > 0 {
		ordered := append([]string(nil), languages...)
		sort.Strings(ordered)
		query.Set("languages", strings.Join(ordered, ","))
	}
	query.Set("page", "1")
	query.Set("per_page", strconv.Itoa(openSubtitlesSearchPerPage))
	query.Set("order_by", "download_count")
	query.Set("order_direction", "desc")
	kind := identity.Kind
	if kind != "episode" {
		kind = "movie"
	}
	query.Set("type", kind)
	imdb := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(identity.IMDbID)), "tt")
	imdbNumber := ""
	for _, r := range imdb {
		if r < '0' || r > '9' {
			imdbNumber = ""
			break
		}
		imdbNumber += string(r)
	}
	imdbNumber = strings.TrimLeft(imdbNumber, "0")
	hasID := false
	if kind == "episode" {
		if imdbNumber != "" {
			query.Set("parent_imdb_id", imdbNumber)
			hasID = true
		} else if identity.TMDBID > 0 {
			query.Set("parent_tmdb_id", strconv.FormatInt(identity.TMDBID, 10))
			hasID = true
		}
		if identity.Episode > 0 {
			if identity.Season >= 0 {
				query.Set("season_number", strconv.Itoa(identity.Season))
			}
			query.Set("episode_number", strconv.Itoa(identity.Episode))
		} else if identity.Season > 0 {
			query.Set("season_number", strconv.Itoa(identity.Season))
		}
	} else {
		if imdbNumber != "" {
			query.Set("imdb_id", imdbNumber)
			hasID = true
		} else if identity.TMDBID > 0 {
			query.Set("tmdb_id", strconv.FormatInt(identity.TMDBID, 10))
			hasID = true
		}
	}
	if !hasID {
		title := truncateSubtitleRunes(sanitizeSubtitleLabel(identity.Title), 120)
		if title != "" {
			query.Set("query", strings.ToLower(title))
		}
		if kind == "movie" && identity.Year > 0 {
			query.Set("year", strconv.Itoa(identity.Year))
		}
	}
	return query
}

var subtitleLanguageSupported = map[string]bool{
	"ab": true, "af": true, "sq": true, "am": true, "ar": true, "an": true, "hy": true, "as": true,
	"at": true, "az-az": true, "az-zb": true, "eu": true, "be": true, "bn": true, "bs": true, "br": true,
	"bg": true, "my": true, "ca": true, "ze": true, "zh-ca": true, "zh-cn": true, "zh-tw": true, "hr": true,
	"cs": true, "da": true, "pr": true, "nl": true, "en": true, "eo": true, "et": true, "ex": true,
	"fi": true, "fr": true, "gd": true, "gl": true, "ka": true, "de": true, "el": true, "he": true,
	"hi": true, "hu": true, "is": true, "ig": true, "id": true, "ia": true, "ga": true, "it": true,
	"ja": true, "kn": true, "kk": true, "km": true, "ko": true, "ku": true, "lv": true, "lt": true,
	"lb": true, "mk": true, "ms": true, "ml": true, "ma": true, "mr": true, "mn": true, "me": true,
	"nv": true, "ne": true, "se": true, "no": true, "oc": true, "or": true, "fa": true, "pl": true,
	"pt-pt": true, "pt-br": true, "pm": true, "ps": true, "ro": true, "ru": true, "sx": true, "sr": true,
	"sd": true, "si": true, "sk": true, "sl": true, "so": true, "es": true, "sw": true, "sv": true,
	"sy": true, "tl": true, "ta": true, "tt": true, "te": true, "tm-td": true, "th": true, "tp": true,
	"tr": true, "tk": true, "uk": true, "ur": true, "uz": true, "vi": true, "cy": true,
}

var subtitleLanguageAliases = map[string]string{
	// Español
	"es": "es", "spa": "es", "sp": "es", "ea": "es", "spanish": "es", "español": "es", "espanol": "es", "castellano": "es",
	// Inglés
	"en": "en", "eng": "en", "english": "en", "inglés": "en", "ingles": "en",
	// Francés
	"fr": "fr", "fra": "fr", "fre": "fr", "french": "fr", "francés": "fr", "frances": "fr",
	// Alemán
	"de": "de", "deu": "de", "ger": "de", "german": "de", "alemán": "de", "aleman": "de",
	// Italiano
	"it": "it", "ita": "it", "italian": "it", "italiano": "it",
	// Portugués
	"pt": "pt-br", "por": "pt-br", "pob": "pt-br", "pb": "pt-br", "pt-br": "pt-br",
	"pt-pt": "pt-pt", "pm": "pm", "portuguese": "pt-br", "portugués": "pt-br", "portugues": "pt-br",
	// Ruso
	"ru": "ru", "rus": "ru", "russian": "ru", "ruso": "ru",
	// Japonés
	"ja": "ja", "jpn": "ja", "japanese": "ja", "japonés": "ja", "japones": "ja",
	// Coreano
	"ko": "ko", "kor": "ko", "korean": "ko", "coreano": "ko",
	// Chino
	"zh": "zh-cn", "chi": "zh-cn", "zho": "zh-cn", "chinese": "zh-cn", "chino": "zh-cn",
	"zh-cn": "zh-cn", "zh-hans": "zh-cn", "zh-sg": "zh-cn",
	"zh-tw": "zh-tw", "zh-hant": "zh-tw", "zh-hk": "zh-tw", "zh-ca": "zh-ca", "ze": "ze",
	// Árabe
	"ar": "ar", "ara": "ar", "arabic": "ar", "árabe": "ar", "arabe": "ar",
	// Hindi
	"hi": "hi", "hin": "hi", "hindi": "hi",
	// Turco
	"tr": "tr", "tur": "tr", "turkish": "tr", "turco": "tr",
	// Polaco
	"pl": "pl", "pol": "pl", "polish": "pl", "polaco": "pl",
	// Neerlandés
	"nl": "nl", "nld": "nl", "dut": "nl", "dutch": "nl", "neerlandés": "nl", "neerlandes": "nl",
	// Nórdicos
	"sv": "sv", "swe": "sv", "swedish": "sv", "sueco": "sv",
	"no": "no", "nor": "no", "nb": "no", "nn": "no", "norwegian": "no", "noruego": "no",
	"da": "da", "dan": "da", "danish": "da", "danés": "da", "danes": "da",
	"fi": "fi", "fin": "fi", "finnish": "fi", "finés": "fi", "fines": "fi",
	"is": "is", "isl": "is", "ice": "is", "icelandic": "is", "islandés": "is", "islandes": "is",
	// Centroeuropa y Este
	"cs": "cs", "ces": "cs", "cze": "cs", "czech": "cs", "checo": "cs",
	"sk": "sk", "slk": "sk", "slo": "sk", "slovak": "sk", "eslovaco": "sk",
	"sl": "sl", "slv": "sl", "slovenian": "sl", "esloveno": "sl",
	"hu": "hu", "hun": "hu", "hungarian": "hu", "húngaro": "hu", "hungaro": "hu",
	"ro": "ro", "ron": "ro", "rum": "ro", "romanian": "ro", "rumano": "ro",
	"bg": "bg", "bul": "bg", "bulgarian": "bg", "búlgaro": "bg", "bularo": "bg",
	"uk": "uk", "ukr": "uk", "ukrainian": "uk", "ucraniano": "uk",
	"be": "be", "bel": "be", "belarusian": "be", "bielorruso": "be",
	"hr": "hr", "hrv": "hr", "croatian": "hr", "croata": "hr",
	"sr": "sr", "srp": "sr", "serbian": "sr", "serbio": "sr",
	"bs": "bs", "bos": "bs", "bosnian": "bs", "bosnio": "bs",
	"mk": "mk", "mkd": "mk", "mac": "mk", "macedonian": "mk", "macedonio": "mk",
	"sq": "sq", "sqi": "sq", "alb": "sq", "albanian": "sq", "albanés": "sq", "albanes": "sq",
	"lt": "lt", "lit": "lt", "lithuanian": "lt", "lituano": "lt",
	"lv": "lv", "lav": "lv", "latvian": "lv", "letón": "lv", "leton": "lv",
	"et": "et", "est": "et", "estonian": "et", "estonio": "et",
	// Grecia y Mediterráneo
	"el": "el", "ell": "el", "gre": "el", "greek": "el", "griego": "el",
	"he": "he", "heb": "he", "iw": "he", "hebrew": "he", "hebreo": "he",
	// Cáucaso y Asia central
	"hy": "hy", "hye": "hy", "arm": "hy", "armenian": "hy", "armenio": "hy",
	"ka": "ka", "kat": "ka", "geo": "ka", "georgian": "ka", "georgiano": "ka",
	"az": "az-az", "aze": "az-az", "az-az": "az-az", "az-zb": "az-zb",
	"kk": "kk", "kaz": "kk", "kazakh": "kk", "kazajo": "kk",
	"uz": "uz", "uzb": "uz", "uzbek": "uz", "uzbeko": "uz",
	"tk": "tk", "tuk": "tk", "turkmen": "tk",
	"fa": "fa", "fas": "fa", "per": "fa", "persian": "fa", "persa": "fa",
	"pr": "pr", "ps": "ps", "pus": "ps",
	// Asia del Sur y Sudeste
	"bn": "bn", "ben": "bn", "bengali": "bn", "bengalí": "bn",
	"ta": "ta", "tam": "ta", "tamil": "ta",
	"te": "te", "tel": "te", "telugu": "te",
	"ml": "ml", "mal": "ml", "malayalam": "ml",
	"kn": "kn", "kan": "kn", "kannada": "kn",
	"mr": "mr", "mar": "mr", "marathi": "mr",
	"gu": "gu", "guj": "gu", "gujarati": "gu",
	"pa": "pa", "pan": "pa", "punjabi": "pa",
	"ne": "ne", "nep": "ne", "nepali": "ne",
	"si": "si", "sin": "si", "sinhala": "si", "sinhalese": "si",
	"ur": "ur", "urd": "ur", "urdu": "ur",
	"km": "km", "khm": "km", "khmer": "km",
	"lo": "lo", "lao": "lo",
	"my": "my", "mya": "my", "bur": "my", "burmese": "my",
	"th": "th", "tha": "th", "thai": "th", "tailandés": "th", "tailandes": "th",
	"vi": "vi", "vie": "vi", "vietnamese": "vi", "vietnamita": "vi",
	"id": "id", "ind": "id", "indonesian": "id", "indonesio": "id",
	"ms": "ms", "msa": "ms", "may": "ms", "malay": "ms", "malayo": "ms",
	"tl": "tl", "tgl": "tl", "fil": "tl", "tagalog": "tl",
	// Europa occidental y otros
	"ca": "ca", "cat": "ca", "catalan": "ca", "catalán": "ca", "catala": "ca",
	"gl": "gl", "glg": "gl", "galician": "gl", "gallego": "gl",
	"eu": "eu", "eus": "eu", "baq": "eu", "basque": "eu", "vasco": "eu",
	"ga": "ga", "gle": "ga", "irish": "ga", "irlandés": "ga",
	"gd": "gd", "gla": "gd", "gaelic": "gd",
	"cy": "cy", "cym": "cy", "welsh": "cy", "galés": "cy",
	"af": "af", "afr": "af", "afrikaans": "af",
	"sw": "sw", "swa": "sw", "swahili": "sw",
	"eo": "eo", "epo": "eo", "esperanto": "eo",
	"la": "la", "lat": "la", "latin": "la", "latín": "la",
	"lb": "lb", "ltz": "lb", "luxembourgish": "lb",
	"ku": "ku", "kur": "ku", "kurdish": "ku",
	"ig": "ig", "ibo": "ig", "igbo": "ig",
}

func normalizeSubtitleLanguageCode(value string) string {
	code := strings.ToLower(strings.TrimSpace(value))
	code = strings.ReplaceAll(code, "_", "-")
	if code == "" || len(code) > 32 {
		return ""
	}
	if canonical, ok := subtitleLanguageAliases[code]; ok && subtitleLanguageSupported[canonical] {
		return canonical
	}
	if subtitleLanguageSupported[code] {
		return code
	}
	if cut := strings.IndexByte(code, '-'); cut > 0 {
		base := code[:cut]
		if canonical, ok := subtitleLanguageAliases[base]; ok && subtitleLanguageSupported[canonical] {
			return canonical
		}
		if subtitleLanguageSupported[base] {
			return base
		}
	}
	return ""
}

func normalizeExternalSubtitleLanguages(input []string) ([]string, bool) {
	if len(input) == 0 {
		return []string{"en", "es"}, true
	}
	seen := map[string]bool{}
	languages := make([]string, 0, len(input))
	for _, raw := range input {
		if len(raw) > 16 || strings.ContainsAny(raw, "\r\n\t ,") {
			return nil, false
		}
		code := normalizeSubtitleLanguageCode(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		languages = append(languages, code)
		if len(languages) > externalSubtitleMaxLanguages {
			return nil, false
		}
	}
	if len(languages) == 0 {
		return nil, false
	}
	sort.Strings(languages)
	return languages, true
}

func truncateSubtitleRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return strings.TrimSpace(value)
	}
	var builder strings.Builder
	count := 0
	for _, r := range value {
		if count >= limit {
			break
		}
		builder.WriteRune(r)
		count++
	}
	return strings.TrimSpace(builder.String())
}

func sanitizeSubtitleLabel(value string) string {
	var builder strings.Builder
	lastSpace := false
	for _, r := range strings.TrimSpace(value) {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' {
			r = ' '
		}
		if r == ' ' {
			if lastSpace {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		builder.WriteRune(r)
		if builder.Len() >= 256 {
			break
		}
	}
	return strings.TrimSpace(builder.String())
}

type openSubtitlesStatusResponse struct {
	Connected bool   `json:"connected"`
	State     string `json:"state"`
}

type externalSubtitleAutoResponse struct {
	Status   string                          `json:"status"`
	ID       string                          `json:"id,omitempty"`
	Label    string                          `json:"label,omitempty"`
	Language string                          `json:"language,omitempty"`
	CueCount int                             `json:"cueCount,omitempty"`
	VTT      string                          `json:"vtt,omitempty"`
	Results  []externalSubtitleCandidateView `json:"results,omitempty"`
}

func (a *API) openSubtitlesStatusForUser(ctx context.Context, userID string) (openSubtitlesStatusResponse, error) {
	if a.openSubtitlesAccounts == nil {
		return openSubtitlesStatusResponse{}, errOpenSubtitlesStoreUnavailable
	}
	connected, err := a.openSubtitlesAccounts.Connected(ctx, userID)
	if err != nil {
		return openSubtitlesStatusResponse{}, err
	}
	state := "disconnected"
	if connected {
		state = "connected"
	}
	return openSubtitlesStatusResponse{Connected: connected, State: state}, nil
}

func (a *API) openSubtitlesStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	status, err := a.openSubtitlesStatusForUser(ctx, requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo consultar el estado de OpenSubtitles.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, status)
}

func validOpenSubtitlesAPIKey(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) < 8 || len(value) > 256 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r <= 0x20 || r == 0x7f || r > 0x7e {
			return false
		}
	}
	return true
}

func (a *API) connectOpenSubtitles(w http.ResponseWriter, r *http.Request) {
	if a.subtitles == nil || a.openSubtitlesAccounts == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la cuenta de OpenSubtitles.")
		return
	}
	var input struct {
		APIKey string `json:"apiKey"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La solicitud de conexión no es válida")
		return
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if !validOpenSubtitlesAPIKey(apiKey) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Introduce una clave API válida de OpenSubtitles")
		return
	}
	ctx, cancel := requestContext(r, 15*time.Second)
	defer cancel()
	userID := requestSession(r).User.ID
	if err := a.subtitles.verifyAPIKey(ctx, apiKey); err != nil {
		if errors.Is(err, errOpenSubtitlesAuth) {
			writeError(w, http.StatusBadRequest, "OPENSUBTITLES_INVALID_CREDENTIALS", "Clave API de OpenSubtitles incorrecta")
			return
		}
		writeExternalSubtitleError(w, err)
		return
	}
	apiKeyCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "apiKey", []byte(apiKey))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la cuenta de OpenSubtitles.")
		return
	}
	if err := a.openSubtitlesAccounts.Save(ctx, userID, apiKeyCipher); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la cuenta de OpenSubtitles.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, openSubtitlesStatusResponse{Connected: true, State: "connected"})
}

func (a *API) disconnectOpenSubtitles(w http.ResponseWriter, r *http.Request) {
	if a.openSubtitlesAccounts == nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo desconectar OpenSubtitles.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	userID := requestSession(r).User.ID
	if err := a.openSubtitlesAccounts.Delete(ctx, userID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo desconectar OpenSubtitles.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) loadOpenSubtitlesCredentials(ctx context.Context, userID string) (string, error) {
	if a.openSubtitlesAccounts == nil {
		return "", errOpenSubtitlesStoreUnavailable
	}
	apiKeyCipher, ok, err := a.openSubtitlesAccounts.Load(ctx, userID)
	if err != nil {
		return "", errOpenSubtitlesStoreUnavailable
	}
	if !ok {
		return "", errOpenSubtitlesNotConnected
	}
	if len(apiKeyCipher) == 0 {
		return "", errOpenSubtitlesKeyRequired
	}
	apiKeyBytes, err := decryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "apiKey", apiKeyCipher)
	if err != nil {
		return "", errOpenSubtitlesNotConnected
	}
	apiKey := strings.TrimSpace(string(apiKeyBytes))
	if apiKey == "" {
		return "", errOpenSubtitlesKeyRequired
	}
	return apiKey, nil
}

func (a *API) searchOpenSubtitlesAsUser(ctx context.Context, userID string, identity openSubtitlesIdentity, languages []string) ([]externalSubtitleCandidate, error) {
	apiKey, err := a.loadOpenSubtitlesCredentials(ctx, userID)
	if err != nil {
		return nil, err
	}
	return a.subtitles.search(ctx, apiKey, identity, languages)
}

func (a *API) downloadOpenSubtitlesAsUser(ctx context.Context, userID string, fileID int64) ([]byte, string, error) {
	apiKey, err := a.loadOpenSubtitlesCredentials(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	return a.subtitles.download(ctx, apiKey, fileID)
}

func (a *API) searchExternalSubtitles(w http.ResponseWriter, r *http.Request) {
	if a.subtitles == nil {
		writeError(w, http.StatusServiceUnavailable, "SUBTITLES_DISABLED", "La búsqueda de subtítulos en OpenSubtitles no está activada")
		return
	}
	var input struct {
		Languages []string `json:"languages"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La solicitud de subtítulos no es válida")
		return
	}
	languages, ok := normalizeExternalSubtitleLanguages(input.Languages)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Los idiomas de subtítulos no son válidos")
		return
	}
	sess, id := requestSession(r), r.PathValue("id")
	now := time.Now()
	a.private.mu.Lock()
	p := a.private.playbacks[id]
	if p == nil || p.UserID != sess.User.ID || p.Closing || now.After(p.ExpiresAt) || (p.Kind != "movie" && p.Kind != "episode") {
		a.private.mu.Unlock()
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
		return
	}
	languageKey := strings.Join(languages, ",")
	if p.SubtitleCandidates != nil && p.SubtitleLanguages == languageKey && now.Sub(p.SubtitleCandidatesAt) < externalSubtitleSearchTTL {
		results := make([]externalSubtitleCandidateView, 0, len(p.SubtitleCandidates))
		for key, candidate := range p.SubtitleCandidates {
			results = append(results, candidateView(key, candidate))
		}
		sortExternalSubtitleViews(results)
		a.private.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		status := "ready"
		if len(results) == 0 {
			status = "empty"
		}
		writeJSON(w, http.StatusOK, externalSubtitleSearchResponse{Status: status, Results: results})
		return
	}
	identity := subtitleIdentityForPlayback(p)
	a.private.mu.Unlock()
	candidates, err := a.searchOpenSubtitlesAsUser(r.Context(), sess.User.ID, identity, languages)
	if err != nil {
		writeExternalSubtitleError(w, err)
		return
	}
	stored, views, err := externalSubtitleCandidateMaps(candidates)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar la búsqueda de subtítulos")
		return
	}
	if !a.storePlaybackSubtitleCandidates(p, id, sess.User.ID, stored, languageKey) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
		return
	}
	status := "ready"
	if len(views) == 0 {
		status = "empty"
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, externalSubtitleSearchResponse{Status: status, Results: views})
}

func candidateView(id string, candidate externalSubtitleCandidate) externalSubtitleCandidateView {
	return externalSubtitleCandidateView{
		ID:              id,
		Label:           candidate.Label,
		Language:        candidate.Language,
		DownloadCount:   candidate.DownloadCount,
		Forced:          candidate.Forced,
		HearingImpaired: candidate.HearingImpaired,
	}
}

func (a *API) downloadExternalSubtitle(w http.ResponseWriter, r *http.Request) {
	if a.subtitles == nil {
		writeError(w, http.StatusServiceUnavailable, "SUBTITLES_DISABLED", "La descarga de subtítulos de OpenSubtitles no está activada")
		return
	}
	var input struct {
		CandidateID string `json:"candidateId"`
	}
	if decodeJSON(w, r, &input) != nil || len(input.CandidateID) < 16 || len(input.CandidateID) > 64 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La solicitud de subtítulos no es válida")
		return
	}
	sess, id := requestSession(r), r.PathValue("id")
	a.private.mu.Lock()
	p := a.private.playbacks[id]
	if p == nil || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) || (p.Kind != "movie" && p.Kind != "episode") {
		a.private.mu.Unlock()
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
		return
	}
	candidate, ok := p.SubtitleCandidates[input.CandidateID]
	if !ok || time.Since(p.SubtitleCandidatesAt) >= externalSubtitleSearchTTL {
		a.private.mu.Unlock()
		writeError(w, http.StatusGone, "SUBTITLE_CANDIDATE_EXPIRED", "La búsqueda de subtítulos ha caducado; vuelve a buscar")
		return
	}
	knownCandidates := make([]externalSubtitleCandidate, 0, len(p.SubtitleCandidates))
	for _, known := range p.SubtitleCandidates {
		knownCandidates = append(knownCandidates, known)
	}
	sortExternalSubtitleCandidates(knownCandidates)
	identity := subtitleIdentityForPlayback(p)
	a.private.mu.Unlock()
	data, _, err := a.downloadOpenSubtitlesAsUser(r.Context(), sess.User.ID, candidate.FileID)
	if err != nil {
		writeExternalSubtitleError(w, err)
		return
	}
	cues, err := parseExternalSubtitle(data)
	if err != nil {
		writeExternalSubtitleError(w, errExternalSubtitleInvalid)
		return
	}
	vtt, err := buildExternalVTT(cues)
	if err != nil {
		writeExternalSubtitleError(w, err)
		return
	}
	response := externalSubtitleDownloadResponse{
		ID:       input.CandidateID,
		Label:    candidate.Label,
		Language: candidate.Language,
		CueCount: len(cues),
		VTT:      vtt,
	}
	a.subtitles.cachePut(openSubtitlesCacheKey(sess.User.ID, identity, candidate.Language), response, knownCandidates)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, response)
}

func chooseOpenSubtitlesCandidate(candidates []externalSubtitleCandidate, language string, preferForced bool) *externalSubtitleCandidate {
	matches := make([]externalSubtitleCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if normalizeSubtitleLanguageCode(candidate.Language) == language {
			matches = append(matches, candidate)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].DownloadCount != matches[j].DownloadCount {
			return matches[i].DownloadCount > matches[j].DownloadCount
		}
		return matches[i].Label < matches[j].Label
	})
	if preferForced {
		for i := range matches {
			if matches[i].Forced {
				return &matches[i]
			}
		}
	} else {
		for i := range matches {
			if !matches[i].Forced {
				return &matches[i]
			}
		}
	}
	return &matches[0]
}

func chooseOpenSubtitlesCandidateForLanguages(candidates []externalSubtitleCandidate, languages []string, preferred string, preferForced bool) *externalSubtitleCandidate {
	checked := map[string]bool{}
	for _, raw := range append([]string{preferred}, languages...) {
		language := normalizeSubtitleLanguageCode(raw)
		if language == "" || checked[language] {
			continue
		}
		checked[language] = true
		if chosen := chooseOpenSubtitlesCandidate(candidates, language, preferForced); chosen != nil {
			return chosen
		}
	}
	return nil
}

func (a *API) autoExternalSubtitle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.subtitles == nil || a.openSubtitlesAccounts == nil {
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "disabled"})
		return
	}
	sess, id := requestSession(r), r.PathValue("id")
	a.private.mu.Lock()
	p := a.private.playbacks[id]
	if p == nil || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) || (p.Kind != "movie" && p.Kind != "episode") {
		a.private.mu.Unlock()
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
		return
	}
	identity := subtitleIdentityForPlayback(p)
	a.private.mu.Unlock()
	connected, err := a.openSubtitlesAccounts.Connected(r.Context(), sess.User.ID)
	if err != nil {
		writeExternalSubtitleError(w, errOpenSubtitlesStoreUnavailable)
		return
	}
	if !connected {
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "disabled"})
		return
	}
	prefs := defaultPlaybackPreferences()
	if a.cfg.DB != nil {
		loaded, loadErr := a.loadPlaybackPreferences(r.Context(), sess.User.ID)
		if loadErr != nil {
			writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "disabled"})
			return
		}
		prefs = loaded
	}
	language := normalizeSubtitleLanguageCode(prefs.SubtitleLanguage)
	if language == "" {
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "disabled"})
		return
	}
	var input struct {
		Languages []string `json:"languages"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La solicitud de subtítulos no es válida")
		return
	}
	languages := []string{language}
	if len(input.Languages) > 0 {
		normalized, ok := normalizeExternalSubtitleLanguages(input.Languages)
		if !ok {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Los idiomas de subtítulos no son válidos")
			return
		}
		languages = normalized
		includesPreferred := false
		for _, item := range languages {
			if item == language {
				includesPreferred = true
				break
			}
		}
		if !includesPreferred {
			languages = append(languages, language)
			sort.Strings(languages)
		}
	}
	languageKey := strings.Join(languages, ",")
	cacheKey := openSubtitlesCacheKey(sess.User.ID, identity, language)
	if cached, cachedCandidates, ok := a.subtitles.cacheGet(cacheKey); ok {
		stored, views, mapErr := externalSubtitleCandidateMaps(cachedCandidates)
		if mapErr != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar la búsqueda de subtítulos")
			return
		}
		if len(views) > 0 && !a.storePlaybackSubtitleCandidates(p, id, sess.User.ID, stored, languageKey) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
			return
		}
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "ready", ID: cached.ID, Label: cached.Label, Language: cached.Language, CueCount: cached.CueCount, VTT: cached.VTT, Results: views})
		return
	}
	candidates, err := a.searchOpenSubtitlesAsUser(r.Context(), sess.User.ID, identity, languages)
	if err != nil {
		if errors.Is(err, errOpenSubtitlesKeyRequired) || errors.Is(err, errOpenSubtitlesNotConnected) {
			writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "disabled"})
			return
		}
		writeExternalSubtitleError(w, err)
		return
	}
	stored, views, err := externalSubtitleCandidateMaps(candidates)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar la búsqueda de subtítulos")
		return
	}
	chosen := chooseOpenSubtitlesCandidateForLanguages(candidates, languages, language, prefs.ForcedSubtitles)
	if chosen == nil {
		if len(views) > 0 && !a.storePlaybackSubtitleCandidates(p, id, sess.User.ID, stored, languageKey) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
			return
		}
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "empty", Results: views})
		return
	}
	data, _, err := a.downloadOpenSubtitlesAsUser(r.Context(), sess.User.ID, chosen.FileID)
	if err != nil {
		writeExternalSubtitleError(w, err)
		return
	}
	cues, err := parseExternalSubtitle(data)
	if err != nil {
		writeExternalSubtitleError(w, errExternalSubtitleInvalid)
		return
	}
	vtt, err := buildExternalVTT(cues)
	if err != nil {
		writeExternalSubtitleError(w, err)
		return
	}
	idToken, err := randomToken(18)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar el subtítulo")
		return
	}
	response := externalSubtitleDownloadResponse{
		ID:       idToken,
		Label:    chosen.Label,
		Language: chosen.Language,
		CueCount: len(cues),
		VTT:      vtt,
	}
	a.subtitles.cachePut(cacheKey, response, candidates)
	if !a.storePlaybackSubtitleCandidates(p, id, sess.User.ID, stored, languageKey) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
		return
	}
	writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "ready", ID: response.ID, Label: response.Label, Language: response.Language, CueCount: response.CueCount, VTT: response.VTT, Results: views})

}

func writeExternalSubtitleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errOpenSubtitlesDisabled):
		writeError(w, http.StatusServiceUnavailable, "SUBTITLES_DISABLED", "La integración con OpenSubtitles no está configurada en el servidor")
	case errors.Is(err, errOpenSubtitlesNotConnected):
		writeError(w, http.StatusConflict, "OPENSUBTITLES_NOT_CONNECTED", "Conecta tu cuenta de OpenSubtitles en Ajustes → Cuenta")
	case errors.Is(err, errOpenSubtitlesKeyRequired):
		writeError(w, http.StatusConflict, "OPENSUBTITLES_KEY_REQUIRED", "Introduce tu clave API de OpenSubtitles en Ajustes → Cuenta")
	case errors.Is(err, errOpenSubtitlesAuth):
		writeError(w, http.StatusConflict, "OPENSUBTITLES_REAUTH", "OpenSubtitles rechazó la autenticación. Revisa tu clave API o vuelve a conectar tu cuenta en Ajustes → Cuenta")
	case errors.Is(err, errOpenSubtitlesStoreUnavailable):
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo acceder a la cuenta de OpenSubtitles")
	case errors.Is(err, errOpenSubtitlesQuota):
		writeError(w, http.StatusTooManyRequests, "SUBTITLES_QUOTA", "Se ha agotado la cuota de descargas de OpenSubtitles")
	case errors.Is(err, errExternalSubtitleInvalid):
		writeError(w, http.StatusUnprocessableEntity, "SUBTITLE_INVALID", "El archivo de subtítulos descargado no tiene un formato válido")
	default:
		writeError(w, http.StatusBadGateway, "SUBTITLES_UNAVAILABLE", "OpenSubtitles no está disponible en este momento")
	}
}

func subtitleIdentityForPlayback(p *playback) openSubtitlesIdentity {
	identity := openSubtitlesIdentity{Kind: p.Kind, Title: p.Title, Season: p.Season, Episode: p.Episode}
	if p.MediaIdentity != nil {
		identity.IMDbID = p.MediaIdentity.IMDbID
		if p.MediaIdentity.TMDBID != nil {
			identity.TMDBID = *p.MediaIdentity.TMDBID
		}
		if p.MediaIdentity.Title != "" {
			identity.Title = p.MediaIdentity.Title
		}
		if p.MediaIdentity.Year != nil {
			identity.Year = *p.MediaIdentity.Year
		}
		if p.MediaIdentity.Kind == "episode" {
			identity.Kind = "episode"
			identity.Season = p.MediaIdentity.Season
			identity.Episode = p.MediaIdentity.Episode
		}
	}
	if identity.Kind != "episode" {
		identity.Kind = "movie"
	}
	return identity
}

func parseExternalSubtitle(data []byte) ([]vodCue, error) {
	if len(data) == 0 || len(data) > openSubtitlesMaxFileBytes {
		return nil, errExternalSubtitleInvalid
	}
	decoded, ok := decodeExternalSubtitleBytes(data)
	if !ok {
		return nil, errExternalSubtitleInvalid
	}
	text := strings.ReplaceAll(decoded, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errExternalSubtitleInvalid
	}
	if strings.HasPrefix(strings.ToUpper(text), "WEBVTT") {
		if idx := strings.IndexByte(text, '\n'); idx >= 0 {
			text = text[idx+1:]
		} else {
			text = ""
		}
	}
	blocks := subtitleBlankLineGap.Split(text, -1)
	cues := make([]vodCue, 0, 64)
	totalTextBytes := 0
	for _, block := range blocks {
		lines := strings.Split(block, "\n")
		for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) == 0 {
			continue
		}
		upperFirst := strings.ToUpper(strings.TrimSpace(lines[0]))
		if strings.HasPrefix(upperFirst, "NOTE") || strings.HasPrefix(upperFirst, "STYLE") || strings.HasPrefix(upperFirst, "REGION") {
			continue
		}
		timingIndex := -1
		for i, line := range lines {
			if strings.Contains(line, "-->") {
				timingIndex = i
				break
			}
		}
		if timingIndex < 0 || timingIndex+1 >= len(lines) {
			continue
		}
		parts := strings.SplitN(lines[timingIndex], "-->", 2)
		if len(parts) != 2 {
			continue
		}
		start, okStart := parseSubtitleTimestamp(parts[0])
		endFields := strings.Fields(strings.TrimSpace(parts[1]))
		if !okStart || len(endFields) == 0 {
			continue
		}
		end, okEnd := parseSubtitleTimestamp(endFields[0])
		if !okEnd || start < 0 || end <= start || end > 7*24*3600 {
			continue
		}
		textValue := cleanExternalSubtitleText(lines[timingIndex+1:])
		if textValue == "" {
			continue
		}
		if len(textValue) > openSubtitlesMaxCueBytes || len(cues) >= openSubtitlesMaxCues {
			return nil, errExternalSubtitleInvalid
		}
		totalTextBytes += len(textValue)
		if totalTextBytes > openSubtitlesMaxVTTBytes {
			return nil, errExternalSubtitleInvalid
		}
		cues = append(cues, vodCue{Start: start, End: end, Text: textValue})
	}
	if len(cues) == 0 {
		return nil, errExternalSubtitleInvalid
	}
	return cues, nil
}

// decodeExternalSubtitleBytes normalizes the common subtitle encodings found in
// the wild (UTF-8 with or without BOM, UTF-16 LE/BE and Windows-1252) into UTF-8
// text. Binary payloads and NUL characters are rejected.
func decodeExternalSubtitleBytes(data []byte) (string, bool) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var decoded []byte
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		value, err := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewDecoder().Bytes(data[2:])
		if err != nil {
			return "", false
		}
		decoded = value
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		value, err := unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder().Bytes(data[2:])
		if err != nil {
			return "", false
		}
		decoded = value
	case utf8.Valid(data) && bytes.IndexByte(data, 0) < 0:
		decoded = data
	case bytes.IndexByte(data, 0) >= 0:
		evenZeros, oddZeros := 0, 0
		for i, b := range data {
			if b != 0 {
				continue
			}
			if i%2 == 0 {
				evenZeros++
			} else {
				oddZeros++
			}
		}
		length := len(data) &^ 1
		if length < 4 || evenZeros == 0 && oddZeros == 0 {
			return "", false
		}
		endian := unicode.LittleEndian
		if evenZeros > oddZeros {
			endian = unicode.BigEndian
		}
		value, err := unicode.UTF16(endian, unicode.IgnoreBOM).NewDecoder().Bytes(data[:length])
		if err != nil {
			return "", false
		}
		decoded = value
	default:
		value, err := charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			return "", false
		}
		decoded = value
	}
	if len(decoded) == 0 || !utf8.Valid(decoded) || bytes.IndexByte(decoded, 0) >= 0 {
		return "", false
	}
	return string(decoded), true
}

func parseSubtitleTimestamp(value string) (float64, bool) {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
	parts := strings.Split(value, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	seconds, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil || seconds < 0 || seconds >= 60 {
		return 0, false
	}
	minutes, err := strconv.Atoi(parts[len(parts)-2])
	if err != nil || minutes < 0 || minutes >= 60 {
		return 0, false
	}
	total := float64(minutes)*60 + seconds
	if len(parts) == 3 {
		hours, err := strconv.Atoi(parts[0])
		if err != nil || hours < 0 || hours > 999 {
			return 0, false
		}
		total += float64(hours) * 3600
	}
	return total, true
}

func cleanExternalSubtitleText(lines []string) string {
	var builder strings.Builder
	for _, line := range lines {
		line = assOverridePattern.ReplaceAllString(line, "")
		line = stripVODMarkup(line)
		line = html.UnescapeString(line)
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteByte('\n')
		}
		builder.WriteString(line)
		if builder.Len() > openSubtitlesMaxCueBytes {
			return ""
		}
	}
	return strings.TrimSpace(builder.String())
}

func buildExternalVTT(cues []vodCue) (string, error) {
	var output strings.Builder
	output.WriteString("WEBVTT\n\n")
	for i, cue := range cues {
		if output.Len() > openSubtitlesMaxVTTBytes {
			return "", errExternalSubtitleInvalid
		}
		fmt.Fprintf(&output, "%d\n%s --> %s\n%s\n\n", i+1, formatVODTimestamp(cue.Start), formatVODTimestamp(cue.End), escapeVODVTT(cue.Text))
	}
	if output.Len() > openSubtitlesMaxVTTBytes {
		return "", errExternalSubtitleInvalid
	}
	return output.String(), nil
}
