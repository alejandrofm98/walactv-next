package api

import (
	"bytes"
	"context"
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
)

var (
	errOpenSubtitlesDisabled    = errors.New("opensubtitles disabled")
	errOpenSubtitlesUnavailable = errors.New("opensubtitles unavailable")
	errOpenSubtitlesAuth        = errors.New("opensubtitles authentication failed")
	errOpenSubtitlesQuota       = errors.New("opensubtitles quota exceeded")
	errExternalSubtitleInvalid  = errors.New("invalid external subtitle")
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

type openSubtitlesService struct {
	client   *http.Client
	apiKey   string
	username string
	password string
	baseURL  string
	now      func() time.Time

	tokenMu sync.Mutex
	loginMu sync.Mutex
	token   string
	tokenAt time.Time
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
		apiKey:   strings.TrimSpace(cfg.OpenSubtitlesAPIKey),
		username: strings.TrimSpace(cfg.OpenSubtitlesUsername),
		password: cfg.OpenSubtitlesPassword,
		baseURL:  base,
		now:      time.Now,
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

func (s *openSubtitlesService) configured() bool {
	return s != nil && strings.TrimSpace(s.apiKey) != ""
}

func (s *openSubtitlesService) snapshot() (baseURL, token string) {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	if s.token != "" && s.now().Sub(s.tokenAt) < openSubtitlesTokenLifetime {
		token = s.token
	}
	return s.baseURL, token
}

func (s *openSubtitlesService) hasCredentials() bool {
	return s != nil && s.username != "" && s.password != ""
}

func (s *openSubtitlesService) allowedURL(u *url.URL) bool {
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	baseURL, _ := s.snapshot()
	base, err := url.Parse(baseURL)
	if err == nil && strings.EqualFold(u.Scheme, base.Scheme) && strings.EqualFold(u.Host, base.Host) {
		return true
	}
	if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "opensubtitles.com" || strings.HasSuffix(host, ".opensubtitles.com") || host == "opensubtitles.org" || strings.HasSuffix(host, ".opensubtitles.org")
}

func (s *openSubtitlesService) ensureToken(ctx context.Context, force bool) (string, error) {
	s.tokenMu.Lock()
	if !force && s.token != "" && s.now().Sub(s.tokenAt) < openSubtitlesTokenLifetime {
		token := s.token
		s.tokenMu.Unlock()
		return token, nil
	}
	baseURL := s.baseURL
	s.tokenMu.Unlock()
	if !s.hasCredentials() {
		return "", nil
	}
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	s.tokenMu.Lock()
	if !force && s.token != "" && s.now().Sub(s.tokenAt) < openSubtitlesTokenLifetime {
		token := s.token
		s.tokenMu.Unlock()
		return token, nil
	}
	baseURL = s.baseURL
	s.tokenMu.Unlock()
	body, err := json.Marshal(map[string]string{"username": s.username, "password": s.password})
	if err != nil {
		return "", errOpenSubtitlesUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/v1/login", bytes.NewReader(body))
	if err != nil {
		return "", errOpenSubtitlesUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Api-Key", s.apiKey)
	req.Header.Set("User-Agent", openSubtitlesUserAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", errOpenSubtitlesUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return "", errOpenSubtitlesAuth
		}
		return "", errOpenSubtitlesUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, openSubtitlesMaxLinkBody+1))
	if err != nil || len(raw) > openSubtitlesMaxLinkBody {
		return "", errOpenSubtitlesUnavailable
	}
	var login openSubtitlesLoginRaw
	if err := json.Unmarshal(raw, &login); err != nil || strings.TrimSpace(login.Token) == "" {
		return "", errOpenSubtitlesUnavailable
	}
	s.tokenMu.Lock()
	s.token = strings.TrimSpace(login.Token)
	s.tokenAt = s.now()
	if host := strings.ToLower(strings.TrimSpace(login.BaseURL)); host == "api.opensubtitles.com" || host == "vip-api.opensubtitles.com" {
		s.baseURL = "https://" + host
	}
	token := s.token
	s.tokenMu.Unlock()
	return token, nil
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

func (s *openSubtitlesService) search(ctx context.Context, identity openSubtitlesIdentity, languages []string) ([]externalSubtitleCandidate, error) {
	if !s.configured() {
		return nil, errOpenSubtitlesDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	baseURL, token := s.snapshot()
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
	req.Header.Set("Api-Key", s.apiKey)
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

func (s *openSubtitlesService) download(ctx context.Context, fileID int64) ([]byte, string, error) {
	if !s.configured() {
		return nil, "", errOpenSubtitlesDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, openSubtitlesRequestTimeout)
	defer cancel()
	token, err := s.ensureToken(ctx, false)
	if err != nil {
		return nil, "", err
	}
	link, fileName, err := s.requestDownloadLink(ctx, fileID, token)
	if errors.Is(err, errOpenSubtitlesAuth) && s.hasCredentials() {
		token, loginErr := s.ensureToken(ctx, true)
		if loginErr != nil {
			return nil, "", loginErr
		}
		link, fileName, err = s.requestDownloadLink(ctx, fileID, token)
	}
	if err != nil {
		return nil, "", err
	}
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, "", errOpenSubtitlesUnavailable
	}
	baseURL, _ := s.snapshot()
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

func (s *openSubtitlesService) requestDownloadLink(ctx context.Context, fileID int64, token string) (string, string, error) {
	baseURL, _ := s.snapshot()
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
	req.Header.Set("Api-Key", s.apiKey)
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

func (a *API) searchExternalSubtitles(w http.ResponseWriter, r *http.Request) {
	if !a.subtitles.configured() {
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
	candidates, err := a.subtitles.search(r.Context(), identity, languages)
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
	if !a.subtitles.configured() {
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
	a.private.mu.Unlock()
	data, _, err := a.subtitles.download(r.Context(), candidate.FileID)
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
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, externalSubtitleDownloadResponse{
		ID:       input.CandidateID,
		Label:    candidate.Label,
		Language: candidate.Language,
		CueCount: len(cues),
		VTT:      vtt,
	})
}

func writeExternalSubtitleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errOpenSubtitlesDisabled):
		writeError(w, http.StatusServiceUnavailable, "SUBTITLES_DISABLED", "La búsqueda de subtítulos en OpenSubtitles no está activada")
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
