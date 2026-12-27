package api

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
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
)

const (
	openSubtitlesDefaultBaseURL  = "https://api.opensubtitles.com"
	openSubtitlesUserAgent       = "WalacTV v1.0"
	openSubtitlesRequestTimeout  = 10 * time.Second
	openSubtitlesMaxSearchBody   = 1 << 20
	openSubtitlesMaxLinkBody     = 64 << 10
	openSubtitlesMaxFileBytes    = 2 << 20
	openSubtitlesMaxVTTBytes     = 2 << 20
	openSubtitlesMaxCandidates   = 20
	openSubtitlesMaxCues         = 8192
	openSubtitlesMaxCueBytes     = 16 << 10
	openSubtitlesTokenLifetime   = 20 * time.Hour
	externalSubtitleSearchTTL    = 2 * time.Minute
	externalSubtitleMaxLanguages = 5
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

type openSubtitlesLoginRaw struct {
	Token   string `json:"token"`
	BaseURL string `json:"base_url"`
}

type openSubtitlesTokenState struct {
	token   string
	tokenAt time.Time
	keyHash [32]byte
}

type openSubtitlesCachedSubtitle struct {
	response externalSubtitleDownloadResponse
	storedAt time.Time
	size     int
}

type openSubtitlesService struct {
	client  *http.Client
	now     func() time.Time
	loginMu sync.Mutex

	mu         sync.Mutex
	baseURL    string
	tokens     map[string]openSubtitlesTokenState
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
		tokens:  map[string]openSubtitlesTokenState{},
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

func openSubtitlesKeyHash(apiKey string) [32]byte {
	return sha256.Sum256([]byte(strings.TrimSpace(apiKey)))
}

func (s *openSubtitlesService) cachedToken(userID, apiKey string) string {
	if userID == "" || strings.TrimSpace(apiKey) == "" {
		return ""
	}
	keyHash := openSubtitlesKeyHash(apiKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.tokens[userID]
	if !ok {
		return ""
	}
	if state.keyHash != keyHash || s.now().Sub(state.tokenAt) >= openSubtitlesTokenLifetime {
		delete(s.tokens, userID)
		return ""
	}
	return state.token
}

func (s *openSubtitlesService) storeToken(userID, apiKey, token string) {
	if userID == "" || token == "" || strings.TrimSpace(apiKey) == "" {
		return
	}
	s.mu.Lock()
	s.tokens[userID] = openSubtitlesTokenState{token: token, tokenAt: s.now(), keyHash: openSubtitlesKeyHash(apiKey)}
	s.mu.Unlock()
}

func (s *openSubtitlesService) invalidateToken(userID string) {
	if userID == "" {
		return
	}
	s.mu.Lock()
	delete(s.tokens, userID)
	s.mu.Unlock()
}

func (s *openSubtitlesService) authenticate(ctx context.Context, userID, apiKey, username, password string, force bool) (string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return "", errOpenSubtitlesKeyRequired
	}
	if !force {
		if token := s.cachedToken(userID, apiKey); token != "" {
			return token, nil
		}
	}
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if !force {
		if token := s.cachedToken(userID, apiKey); token != "" {
			return token, nil
		}
	}
	login, err := s.login(ctx, apiKey, username, password)
	if err != nil {
		return "", err
	}
	s.storeToken(userID, apiKey, login.Token)
	return login.Token, nil
}

func (s *openSubtitlesService) login(ctx context.Context, apiKey, username, password string) (openSubtitlesLoginRaw, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesKeyRequired
	}
	if strings.TrimSpace(username) == "" || password == "" {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesAuth
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"username": strings.TrimSpace(username), "password": password})
	if err != nil {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.currentBaseURL(), "/")+"/api/v1/login", bytes.NewReader(body))
	if err != nil {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Api-Key", apiKey)
	req.Header.Set("User-Agent", openSubtitlesUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return openSubtitlesLoginRaw{}, errOpenSubtitlesAuth
		}
		return openSubtitlesLoginRaw{}, openSubtitlesStatusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, openSubtitlesMaxLinkBody+1))
	if err != nil || len(raw) > openSubtitlesMaxLinkBody {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesUnavailable
	}
	var login openSubtitlesLoginRaw
	if err := json.Unmarshal(raw, &login); err != nil || strings.TrimSpace(login.Token) == "" {
		return openSubtitlesLoginRaw{}, errOpenSubtitlesUnavailable
	}
	login.Token = strings.TrimSpace(login.Token)
	if host := strings.ToLower(strings.TrimSpace(login.BaseURL)); host == "api.opensubtitles.com" || host == "vip-api.opensubtitles.com" {
		s.mu.Lock()
		s.baseURL = "https://" + host
		s.mu.Unlock()
	}
	return login, nil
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

func (s *openSubtitlesService) cacheGet(key string) (externalSubtitleDownloadResponse, bool) {
	if key == "" {
		return externalSubtitleDownloadResponse{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.cache[key]
	if !ok {
		return externalSubtitleDownloadResponse{}, false
	}
	if s.now().Sub(entry.storedAt) >= openSubtitlesCacheTTL {
		delete(s.cache, key)
		s.cacheBytes -= entry.size
		if s.cacheBytes < 0 {
			s.cacheBytes = 0
		}
		return externalSubtitleDownloadResponse{}, false
	}
	return entry.response, true
}

func (s *openSubtitlesService) cachePut(key string, response externalSubtitleDownloadResponse) {
	if key == "" || response.VTT == "" || len(response.VTT) > openSubtitlesMaxVTTBytes {
		return
	}
	size := len(response.VTT) + len(response.Label) + len(response.Language) + 96
	if size > openSubtitlesCacheMaxBytes {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if old, ok := s.cache[key]; ok {
		s.cacheBytes -= old.size
	}
	s.cache[key] = openSubtitlesCachedSubtitle{response: response, storedAt: now, size: size}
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
	Save(ctx context.Context, userID string, usernameCiphertext, passwordCiphertext, apiKeyCiphertext []byte) error
	Load(ctx context.Context, userID string) (usernameCiphertext, passwordCiphertext, apiKeyCiphertext []byte, ok bool, err error)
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

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func (s *postgresOpenSubtitlesAccountStore) Save(ctx context.Context, userID string, usernameCiphertext, passwordCiphertext, apiKeyCiphertext []byte) error {
	if s == nil || s.db == nil {
		return errOpenSubtitlesStoreUnavailable
	}
	_, err := s.db.Exec(ctx, `INSERT INTO opensubtitles_accounts(user_id,username_ciphertext,password_ciphertext,api_key_ciphertext,updated_at)
		VALUES($1,$2,$3,$4,now())
		ON CONFLICT (user_id) DO UPDATE SET username_ciphertext=EXCLUDED.username_ciphertext,
		password_ciphertext=EXCLUDED.password_ciphertext,api_key_ciphertext=EXCLUDED.api_key_ciphertext,updated_at=now()`,
		userID, usernameCiphertext, passwordCiphertext, nullableBytes(apiKeyCiphertext))
	return err
}

func (s *postgresOpenSubtitlesAccountStore) Load(ctx context.Context, userID string) ([]byte, []byte, []byte, bool, error) {
	if s == nil || s.db == nil {
		return nil, nil, nil, false, errOpenSubtitlesStoreUnavailable
	}
	var usernameCiphertext, passwordCiphertext, apiKeyCiphertext []byte
	err := s.db.QueryRow(ctx, `SELECT username_ciphertext,password_ciphertext,api_key_ciphertext FROM opensubtitles_accounts WHERE user_id=$1`, userID).Scan(&usernameCiphertext, &passwordCiphertext, &apiKeyCiphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, nil, false, err
	}
	return usernameCiphertext, passwordCiphertext, apiKeyCiphertext, true, nil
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

func (s *openSubtitlesService) search(ctx context.Context, apiKey, token string, identity openSubtitlesIdentity, languages []string) ([]externalSubtitleCandidate, error) {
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
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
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
		if len(attrs.Files) == 0 || attrs.Files[0].FileID <= 0 || seen[attrs.Files[0].FileID] {
			continue
		}
		fileName := sanitizeSubtitleLabel(attrs.Files[0].FileName)
		release := sanitizeSubtitleLabel(attrs.Release)
		label := release
		if label == "" {
			label = strings.TrimSuffix(fileName, filepath.Ext(fileName))
		}
		if label == "" {
			label = sanitizeSubtitleLabel(attrs.FeatureDetails.Title)
		}
		if label == "" {
			label = "Subtítulo"
		}
		label = truncateSubtitleRunes(label, 128)
		language := normalizeSubtitleLanguageCode(attrs.Language)
		if language == "" {
			continue
		}
		forced := attrs.ForeignParts || strings.Contains(strings.ToLower(release+" "+fileName), "forced") || strings.Contains(strings.ToLower(release+" "+fileName), "forzad")
		seen[attrs.Files[0].FileID] = true
		candidates = append(candidates, externalSubtitleCandidate{
			FileID:          attrs.Files[0].FileID,
			Label:           label,
			Language:        language,
			DownloadCount:   attrs.DownloadCount,
			Forced:          forced,
			HearingImpaired: attrs.HearingImpaired,
		})
	}
	return candidates, nil
}

func (s *openSubtitlesService) download(ctx context.Context, apiKey, token string, fileID int64) ([]byte, string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, "", errOpenSubtitlesKeyRequired
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	link, fileName, err := s.requestDownloadLink(ctx, apiKey, fileID, token)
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

func (s *openSubtitlesService) requestDownloadLink(ctx context.Context, apiKey string, fileID int64, token string) (string, string, error) {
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
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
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
		query.Set("languages", strings.Join(languages, ","))
	}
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

func normalizeSubtitleLanguageCode(value string) string {
	code := strings.ToLower(strings.TrimSpace(value))
	code = strings.ReplaceAll(code, "_", "-")
	if cut := strings.IndexByte(code, '-'); cut > 0 {
		code = code[:cut]
	}
	aliases := map[string]string{
		"spa": "es", "es": "es", "eng": "en", "en": "en", "fre": "fr", "fra": "fr", "fr": "fr",
		"ger": "de", "deu": "de", "de": "de", "ita": "it", "it": "it", "por": "pt", "pt": "pt",
		"rus": "ru", "ru": "ru", "jpn": "ja", "ja": "ja", "kor": "ko", "ko": "ko",
		"chi": "zh", "zho": "zh", "zh": "zh", "ara": "ar", "ar": "ar", "hin": "hi", "hi": "hi",
		"tur": "tr", "tr": "tr", "pol": "pl", "pl": "pl", "nld": "nl", "dut": "nl", "nl": "nl",
		"swe": "sv", "sv": "sv", "nor": "no", "no": "no", "dan": "da", "da": "da", "fin": "fi", "fi": "fi",
		"ces": "cs", "cze": "cs", "cs": "cs", "ell": "el", "gre": "el", "el": "el",
		"heb": "he", "he": "he", "hun": "hu", "hu": "hu", "ron": "ro", "rum": "ro", "ro": "ro",
		"ukr": "uk", "uk": "uk", "cat": "ca", "ca": "ca", "glg": "gl", "gl": "gl",
		"eus": "eu", "baq": "eu", "eu": "eu", "tha": "th", "th": "th", "vie": "vi", "vi": "vi",
		"ind": "id", "id": "id",
	}
	return aliases[code]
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
	Status   string `json:"status"`
	ID       string `json:"id,omitempty"`
	Label    string `json:"label,omitempty"`
	Language string `json:"language,omitempty"`
	CueCount int    `json:"cueCount,omitempty"`
	VTT      string `json:"vtt,omitempty"`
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

func validOpenSubtitlesUsername(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > 120 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validOpenSubtitlesPassword(value string) bool {
	if len(value) == 0 || len(value) > 256 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if r == 0 || r == '\r' || r == '\n' {
			return false
		}
	}
	return true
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
		Username string `json:"username"`
		Password string `json:"password"`
		APIKey   string `json:"apiKey"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La solicitud de conexión no es válida")
		return
	}
	username := strings.TrimSpace(input.Username)
	if !validOpenSubtitlesUsername(username) || !validOpenSubtitlesPassword(input.Password) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Introduce un usuario y una contraseña válidos de OpenSubtitles")
		return
	}
	personalKey := strings.TrimSpace(input.APIKey)
	if !validOpenSubtitlesAPIKey(personalKey) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Introduce una clave API válida de OpenSubtitles")
		return
	}
	apiKey := personalKey
	ctx, cancel := requestContext(r, 15*time.Second)
	defer cancel()
	userID := requestSession(r).User.ID
	if _, err := a.subtitles.authenticate(ctx, userID, apiKey, username, input.Password, true); err != nil {
		if errors.Is(err, errOpenSubtitlesAuth) {
			writeError(w, http.StatusBadRequest, "OPENSUBTITLES_INVALID_CREDENTIALS", "Usuario, contraseña o clave API de OpenSubtitles incorrectos")
			return
		}
		writeExternalSubtitleError(w, err)
		return
	}
	usernameCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "username", []byte(username))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la cuenta de OpenSubtitles.")
		return
	}
	passwordCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "password", []byte(input.Password))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la cuenta de OpenSubtitles.")
		return
	}
	apiKeyCipher, err := encryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "apiKey", []byte(personalKey))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INTEGRATION_STORE_UNAVAILABLE", "No se pudo guardar la cuenta de OpenSubtitles.")
		return
	}
	if err := a.openSubtitlesAccounts.Save(ctx, userID, usernameCipher, passwordCipher, apiKeyCipher); err != nil {
		a.subtitles.invalidateToken(userID)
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
	if a.subtitles != nil {
		a.subtitles.invalidateToken(userID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) loadOpenSubtitlesCredentials(ctx context.Context, userID string) (username, password, apiKey string, err error) {
	if a.openSubtitlesAccounts == nil {
		return "", "", "", errOpenSubtitlesStoreUnavailable
	}
	usernameCipher, passwordCipher, apiKeyCipher, ok, err := a.openSubtitlesAccounts.Load(ctx, userID)
	if err != nil {
		return "", "", "", errOpenSubtitlesStoreUnavailable
	}
	if !ok || len(usernameCipher) == 0 || len(passwordCipher) == 0 {
		return "", "", "", errOpenSubtitlesNotConnected
	}
	usernameBytes, err := decryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "username", usernameCipher)
	if err != nil {
		return "", "", "", errOpenSubtitlesNotConnected
	}
	passwordBytes, err := decryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "password", passwordCipher)
	if err != nil {
		return "", "", "", errOpenSubtitlesNotConnected
	}
	if len(apiKeyCipher) == 0 {
		return "", "", "", errOpenSubtitlesKeyRequired
	}
	apiKeyBytes, decryptErr := decryptOpenSubtitlesCredential(a.cfg.EncryptionKey, userID, "apiKey", apiKeyCipher)
	if decryptErr != nil {
		return "", "", "", errOpenSubtitlesNotConnected
	}
	apiKey = strings.TrimSpace(string(apiKeyBytes))
	if apiKey == "" {
		return "", "", "", errOpenSubtitlesKeyRequired
	}
	return string(usernameBytes), string(passwordBytes), apiKey, nil
}

func (a *API) openSubtitlesSession(ctx context.Context, userID string, force bool) (apiKey, token string, err error) {
	username, password, apiKey, err := a.loadOpenSubtitlesCredentials(ctx, userID)
	if err != nil {
		return "", "", err
	}
	token, err = a.subtitles.authenticate(ctx, userID, apiKey, username, password, force)
	return apiKey, token, err
}

func (a *API) searchOpenSubtitlesAsUser(ctx context.Context, userID string, identity openSubtitlesIdentity, languages []string) ([]externalSubtitleCandidate, error) {
	apiKey, token, err := a.openSubtitlesSession(ctx, userID, false)
	if err != nil {
		return nil, err
	}
	items, err := a.subtitles.search(ctx, apiKey, token, identity, languages)
	if errors.Is(err, errOpenSubtitlesAuth) {
		a.subtitles.invalidateToken(userID)
		apiKey, token, err = a.openSubtitlesSession(ctx, userID, true)
		if err != nil {
			return nil, err
		}
		items, err = a.subtitles.search(ctx, apiKey, token, identity, languages)
		if errors.Is(err, errOpenSubtitlesAuth) {
			a.subtitles.invalidateToken(userID)
		}
	}
	return items, err
}

func (a *API) downloadOpenSubtitlesAsUser(ctx context.Context, userID string, fileID int64) ([]byte, string, error) {
	apiKey, token, err := a.openSubtitlesSession(ctx, userID, false)
	if err != nil {
		return nil, "", err
	}
	data, fileName, err := a.subtitles.download(ctx, apiKey, token, fileID)
	if errors.Is(err, errOpenSubtitlesAuth) {
		a.subtitles.invalidateToken(userID)
		apiKey, token, err = a.openSubtitlesSession(ctx, userID, true)
		if err != nil {
			return nil, "", err
		}
		data, fileName, err = a.subtitles.download(ctx, apiKey, token, fileID)
		if errors.Is(err, errOpenSubtitlesAuth) {
			a.subtitles.invalidateToken(userID)
		}
	}
	return data, fileName, err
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
		sort.Slice(results, func(i, j int) bool {
			return results[i].DownloadCount > results[j].DownloadCount
		})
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
	stored := make(map[string]externalSubtitleCandidate, len(candidates))
	views := make([]externalSubtitleCandidateView, 0, len(candidates))
	for _, candidate := range candidates {
		opaque, err := randomToken(18)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo preparar la búsqueda de subtítulos")
			return
		}
		stored[opaque] = candidate
		views = append(views, candidateView(opaque, candidate))
	}
	a.private.mu.Lock()
	if a.private.playbacks[id] != p || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) {
		a.private.mu.Unlock()
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Reproducción no encontrada")
		return
	}
	p.SubtitleCandidates = stored
	p.SubtitleLanguages = languageKey
	p.SubtitleCandidatesAt = time.Now()
	a.private.mu.Unlock()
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
	a.subtitles.cachePut(openSubtitlesCacheKey(sess.User.ID, identity, candidate.Language), response)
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
	cacheKey := openSubtitlesCacheKey(sess.User.ID, identity, language)
	if cached, ok := a.subtitles.cacheGet(cacheKey); ok {
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "ready", ID: cached.ID, Label: cached.Label, Language: cached.Language, CueCount: cached.CueCount, VTT: cached.VTT})
		return
	}
	candidates, err := a.searchOpenSubtitlesAsUser(r.Context(), sess.User.ID, identity, []string{language})
	if err != nil {
		if errors.Is(err, errOpenSubtitlesKeyRequired) || errors.Is(err, errOpenSubtitlesNotConnected) {
			writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "disabled"})
			return
		}
		writeExternalSubtitleError(w, err)
		return
	}
	chosen := chooseOpenSubtitlesCandidate(candidates, language, prefs.ForcedSubtitles)
	if chosen == nil {
		writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "empty"})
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
	a.subtitles.cachePut(cacheKey, response)
	writeJSON(w, http.StatusOK, externalSubtitleAutoResponse{Status: "ready", ID: response.ID, Label: response.Label, Language: response.Language, CueCount: response.CueCount, VTT: response.VTT})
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
		writeError(w, http.StatusConflict, "OPENSUBTITLES_REAUTH", "Vuelve a conectar tu cuenta de OpenSubtitles en Ajustes → Cuenta")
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
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, errExternalSubtitleInvalid
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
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
