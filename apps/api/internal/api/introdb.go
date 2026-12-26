package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	introDBBaseURL           = "https://api.introdb.app"
	introDBRequestTimeout    = 3 * time.Second
	introDBMaxBody           = 64 << 10
	introDBMaxConcurrent     = 4
	introDBCooldown          = 30 * time.Second
	introDBMaxCooldown       = 5 * time.Minute
	introDBReadyTTL          = 7 * 24 * time.Hour
	introDBUnknownTTL        = 6 * time.Hour
	introDBMaxSegmentEndSec  = 24 * 60 * 60
	introDBCacheWriteTimeout = 2 * time.Second
)

var introDBIMDbPattern = regexp.MustCompile(`^tt[0-9]{7,8}$`)

var (
	errIntroDBCooldown = errors.New("introdb cooldown")
	errIntroDBBusy     = errors.New("introdb busy")
	errIntroDBIdentity = errors.New("introdb identity")
)

type PlaybackSegment struct {
	StartSeconds float64 `json:"startSeconds"`
	EndSeconds   float64 `json:"endSeconds"`
}

type EpisodeSegments struct {
	Status      string           `json:"status"`
	Intro       *PlaybackSegment `json:"intro,omitempty"`
	Recap       *PlaybackSegment `json:"recap,omitempty"`
	Outro       *PlaybackSegment `json:"outro,omitempty"`
	PostCredits *PlaybackSegment `json:"postCredits,omitempty"`
}

type introDBSegment struct {
	StartSec *float64 `json:"start_sec"`
	EndSec   *float64 `json:"end_sec"`
	StartMs  *float64 `json:"start_ms"`
	EndMs    *float64 `json:"end_ms"`
}

type introDBResponse struct {
	IMDbID      string          `json:"imdb_id"`
	MediaType   string          `json:"media_type"`
	IsMovie     bool            `json:"is_movie"`
	Season      int             `json:"season"`
	Episode     int             `json:"episode"`
	Intro       *introDBSegment `json:"intro"`
	Recap       *introDBSegment `json:"recap"`
	Outro       *introDBSegment `json:"outro"`
	PostCredits *introDBSegment `json:"post_credits"`
	NoIntro     bool            `json:"no_intro"`
	NoRecap     bool            `json:"no_recap"`
	NoOutro     bool            `json:"no_outro"`
}

type introDBFlight struct {
	done     chan struct{}
	segments EpisodeSegments
	ttl      time.Duration
	err      error
}

type introDBService struct {
	client *http.Client
	base   string
	now    func() time.Time
	slots  chan struct{}

	cooldownMu    sync.Mutex
	cooldownUntil time.Time

	flightMu sync.Mutex
	flights  map[string]*introDBFlight
}

func newIntroDBService(cfg Config) *introDBService {
	transport := http.DefaultTransport
	if cfg.HTTPClient != nil && cfg.HTTPClient.Transport != nil {
		transport = cfg.HTTPClient.Transport
	}
	return &introDBService{
		client: &http.Client{
			Transport: transport,
			Timeout:   introDBRequestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		base:    introDBBaseURL,
		now:     time.Now,
		slots:   make(chan struct{}, introDBMaxConcurrent),
		flights: map[string]*introDBFlight{},
	}
}

func (s *introDBService) currentlyCoolingDown(now time.Time) bool {
	s.cooldownMu.Lock()
	defer s.cooldownMu.Unlock()
	return now.Before(s.cooldownUntil)
}

func (s *introDBService) coolDown(now time.Time, retryAfter int) {
	delay := introDBCooldown
	if retryAfter > 0 {
		delay = time.Duration(retryAfter) * time.Second
		if delay > introDBMaxCooldown {
			delay = introDBMaxCooldown
		}
	}
	until := now.Add(delay)
	s.cooldownMu.Lock()
	if until.After(s.cooldownUntil) {
		s.cooldownUntil = until
	}
	s.cooldownMu.Unlock()
}

func (s *introDBService) fetch(ctx context.Context, imdbID string, season, episode int) (EpisodeSegments, time.Duration, error) {
	if !introDBIMDbPattern.MatchString(imdbID) || season < 1 || episode < 1 {
		return EpisodeSegments{}, 0, errIntroDBIdentity
	}
	if s.currentlyCoolingDown(s.now()) {
		return EpisodeSegments{}, 0, errIntroDBCooldown
	}
	key := fmt.Sprintf("%s:%d:%d", imdbID, season, episode)
	s.flightMu.Lock()
	if flight, ok := s.flights[key]; ok {
		s.flightMu.Unlock()
		select {
		case <-flight.done:
			return flight.segments, flight.ttl, flight.err
		case <-ctx.Done():
			return EpisodeSegments{}, 0, ctx.Err()
		}
	}
	flight := &introDBFlight{done: make(chan struct{})}
	s.flights[key] = flight
	s.flightMu.Unlock()

	segments, ttl, err := s.doFetch(ctx, imdbID, season, episode)
	flight.segments, flight.ttl, flight.err = segments, ttl, err
	s.flightMu.Lock()
	delete(s.flights, key)
	s.flightMu.Unlock()
	close(flight.done)
	return segments, ttl, err
}

func (s *introDBService) doFetch(ctx context.Context, imdbID string, season, episode int) (EpisodeSegments, time.Duration, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return EpisodeSegments{}, 0, errIntroDBBusy
	}
	requestCtx, cancel := context.WithTimeout(ctx, introDBRequestTimeout)
	defer cancel()
	endpoint, err := url.Parse(s.base + "/segments")
	if err != nil {
		return EpisodeSegments{}, 0, err
	}
	query := endpoint.Query()
	query.Set("imdb_id", imdbID)
	query.Set("season", strconv.Itoa(season))
	query.Set("episode", strconv.Itoa(episode))
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return EpisodeSegments{}, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "WalacTV/1")
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			s.coolDown(s.now(), 0)
		}
		return EpisodeSegments{}, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			retryAfter, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After")))
			s.coolDown(s.now(), retryAfter)
		}
		return EpisodeSegments{}, 0, fmt.Errorf("introdb status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, introDBMaxBody+1))
	if err != nil {
		if ctx.Err() == nil {
			s.coolDown(s.now(), 0)
		}
		return EpisodeSegments{}, 0, err
	}
	if len(body) > introDBMaxBody {
		return EpisodeSegments{}, 0, errors.New("introdb response too large")
	}
	var raw introDBResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return EpisodeSegments{}, 0, errors.New("invalid introdb response")
	}
	return normalizeIntroDBResponse(raw, imdbID, season, episode)
}

func normalizeIntroDBResponse(raw introDBResponse, imdbID string, season, episode int) (EpisodeSegments, time.Duration, error) {
	if raw.IsMovie || raw.MediaType != "tv" || !strings.EqualFold(raw.IMDbID, imdbID) || raw.Season != season || raw.Episode != episode {
		return EpisodeSegments{}, 0, errors.New("introdb response does not match request")
	}
	out := EpisodeSegments{Status: "empty"}
	if segment, ok := introDBSegmentSeconds(raw.Intro); ok && segment != nil {
		out.Intro = segment
	}
	if segment, ok := introDBSegmentSeconds(raw.Recap); ok && segment != nil {
		out.Recap = segment
	}
	if segment, ok := introDBSegmentSeconds(raw.Outro); ok && segment != nil {
		out.Outro = segment
	}
	if segment, ok := introDBSegmentSeconds(raw.PostCredits); ok && segment != nil {
		out.PostCredits = segment
	}
	hasSegments := out.Intro != nil || out.Recap != nil || out.Outro != nil || out.PostCredits != nil
	if hasSegments {
		out.Status = "ready"
		return out, introDBReadyTTL, nil
	}
	if raw.NoIntro && raw.NoOutro {
		return out, introDBReadyTTL, nil
	}
	return out, introDBUnknownTTL, nil
}

func introDBSegmentSeconds(raw *introDBSegment) (*PlaybackSegment, bool) {
	if raw == nil {
		return nil, true
	}
	var start, end float64
	switch {
	case raw.StartMs != nil && raw.EndMs != nil:
		start, end = *raw.StartMs/1000, *raw.EndMs/1000
	case raw.StartSec != nil && raw.EndSec != nil:
		start, end = *raw.StartSec, *raw.EndSec
	default:
		// An incomplete segment is ignored without discarding the other segments.
		return nil, false
	}
	start = roundSegmentSecond(start)
	end = roundSegmentSecond(end)
	if math.IsNaN(start) || math.IsInf(start, 0) || math.IsNaN(end) || math.IsInf(end, 0) || start < 0 || end <= start || end > introDBMaxSegmentEndSec {
		return nil, false
	}
	return &PlaybackSegment{StartSeconds: start, EndSeconds: end}, true
}

func roundSegmentSecond(value float64) float64 {
	return math.Round(value*1000) / 1000
}

func (a *API) getEpisodeSegments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	seriesID, episodeID := r.PathValue("seriesId"), r.PathValue("episodeId")
	if !numericID(seriesID) || !numericID(episodeID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Referencia de episodio no válida.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 15*time.Second)
	defer cancel()
	src, ok, err := a.private.sourceFor(ctx, sess, r.PathValue("id"))
	if !ok {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
		} else {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la fuente.")
		}
		return
	}
	if a.cfg.DB == nil {
		writeJSON(w, http.StatusOK, EpisodeSegments{Status: "unavailable"})
		return
	}
	var active bool
	err = a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM sources s
		JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation
			AND e.kind='series' AND e.id=$3
		WHERE s.id=$1 AND s.user_id=$2)`, src.ID, sess.User.ID, seriesID).Scan(&active)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el catálogo guardado.")
		return
	}
	if !active {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la serie.")
		return
	}
	data, err := a.private.episodes(ctx, src, seriesID)
	if err != nil {
		providerError(w, err)
		return
	}
	var selected *Episode
	for i := range data.episodes[seriesID] {
		if data.episodes[seriesID][i].ID == episodeID {
			episode := data.episodes[seriesID][i]
			selected = &episode
			break
		}
	}
	if selected == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el episodio.")
		return
	}
	if selected.Season < 1 || selected.Episode < 1 {
		writeJSON(w, http.StatusOK, EpisodeSegments{Status: "unavailable"})
		return
	}
	identity := a.resolvePlaybackIdentity(ctx, sess.User.ID, src.ID, "episode", episodeID, seriesID, selected)
	if identity == nil || !introDBIMDbPattern.MatchString(identity.IMDbID) {
		writeJSON(w, http.StatusOK, EpisodeSegments{Status: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, a.lookupEpisodeSegments(ctx, identity.IMDbID, selected.Season, selected.Episode))
}

func (a *API) lookupEpisodeSegments(ctx context.Context, imdbID string, season, episode int) EpisodeSegments {
	if a.cfg.DB != nil {
		if cached, ok := a.readSegmentCache(ctx, imdbID, season, episode); ok {
			return cached
		}
	}
	if a.segments == nil {
		return EpisodeSegments{Status: "unavailable"}
	}
	segments, ttl, err := a.segments.fetch(ctx, imdbID, season, episode)
	if err != nil {
		return EpisodeSegments{Status: "unavailable"}
	}
	if a.cfg.DB != nil {
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), introDBCacheWriteTimeout)
		defer cancel()
		_, _ = a.cfg.DB.Exec(writeCtx, `INSERT INTO introdb_segment_cache(imdb_id,season,episode,status,payload,fetched_at,expires_at)
			VALUES($1,$2,$3,$4,$5::jsonb,now(),now()+make_interval(secs=>$6))
			ON CONFLICT(imdb_id,season,episode) DO UPDATE
			SET status=EXCLUDED.status,payload=EXCLUDED.payload,fetched_at=EXCLUDED.fetched_at,expires_at=EXCLUDED.expires_at`,
			imdbID, season, episode, segments.Status, mustMarshalSegments(segments), ttl.Seconds())
	}
	return segments
}

func mustMarshalSegments(segments EpisodeSegments) string {
	encoded, err := json.Marshal(segments)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func (a *API) readSegmentCache(ctx context.Context, imdbID string, season, episode int) (EpisodeSegments, bool) {
	var status string
	var payload []byte
	err := a.cfg.DB.QueryRow(ctx, `SELECT status,payload FROM introdb_segment_cache
		WHERE imdb_id=$1 AND season=$2 AND episode=$3 AND expires_at>now()`, imdbID, season, episode).Scan(&status, &payload)
	if err != nil {
		return EpisodeSegments{}, false
	}
	var out EpisodeSegments
	if json.Unmarshal(payload, &out) != nil {
		return EpisodeSegments{}, false
	}
	if status != "ready" && status != "empty" {
		return EpisodeSegments{}, false
	}
	out.Status = status
	out.Intro = validCachedSegment(out.Intro)
	out.Recap = validCachedSegment(out.Recap)
	out.Outro = validCachedSegment(out.Outro)
	out.PostCredits = validCachedSegment(out.PostCredits)
	hasSegments := out.Intro != nil || out.Recap != nil || out.Outro != nil || out.PostCredits != nil
	if status == "empty" && hasSegments {
		return EpisodeSegments{}, false
	}
	if status == "ready" && !hasSegments {
		return EpisodeSegments{}, false
	}
	return out, true
}

func validCachedSegment(segment *PlaybackSegment) *PlaybackSegment {
	if segment == nil {
		return nil
	}
	if math.IsNaN(segment.StartSeconds) || math.IsInf(segment.StartSeconds, 0) || math.IsNaN(segment.EndSeconds) || math.IsInf(segment.EndSeconds, 0) {
		return nil
	}
	if segment.StartSeconds < 0 || segment.EndSeconds <= segment.StartSeconds || segment.EndSeconds > introDBMaxSegmentEndSec {
		return nil
	}
	return segment
}
