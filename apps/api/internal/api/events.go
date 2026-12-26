package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	nethtml "golang.org/x/net/html"
)

const (
	eventsSourceURL             = "https://www.futbolenlatv.es/deporte"
	eventsSourceName            = "futbolenlatv"
	eventsFetchTimeout          = 15 * time.Second
	eventsCacheTTL              = 2 * time.Minute
	eventsStaleTTL              = 30 * time.Minute
	eventsFailureCooldown       = 30 * time.Second
	eventsMaxSourceBytes        = 4 << 20
	eventsMaxDays               = 7
	eventsMaxRows               = 6000
	eventsMaxEventsPerDay       = 400
	eventsMaxChannelsPerEvent   = 32
	eventsMaxProviderCandidates = 20000
	eventsMaxProviderVariants   = 16
	eventsUserAgent             = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	eventsRequestAccept         = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	eventsRequestAcceptLanguage = "es-ES,es;q=0.9,en;q=0.8"
)

var (
	errEventsMalformed   = errors.New("events response is malformed")
	errEventsTooLarge    = errors.New("events response is too large")
	errEventsUnavailable = errors.New("events source unavailable")
	eventDatePattern     = regexp.MustCompile(`\b(\d{2})/(\d{2})/(\d{4})\b`)
	eventTimePattern     = regexp.MustCompile(`^([01]?[0-9]|2[0-3]):([0-5][0-9])$`)
)

type sportsEventChannel struct {
	Source   string        `json:"source"`
	Name     string        `json:"name"`
	GroupKey string        `json:"-"`
	Provider *CatalogItem  `json:"provider,omitempty"`
	Variants []CatalogItem `json:"variants,omitempty"`
}

type sportsEvent struct {
	ID               string               `json:"id"`
	Date             string               `json:"date"`
	Time             string               `json:"time"`
	Sport            string               `json:"sport"`
	Competition      string               `json:"competition,omitempty"`
	CompetitionStage string               `json:"competitionStage,omitempty"`
	Teams            string               `json:"teams"`
	Channels         []sportsEventChannel `json:"channels"`
}

type sportsEventDay struct {
	Date   string        `json:"date"`
	Events []sportsEvent `json:"events"`
}

type sportsEventsFeed struct {
	Source string           `json:"source"`
	Days   []sportsEventDay `json:"days"`
}

type sportsEventsResponse struct {
	Source    string           `json:"source"`
	FetchedAt time.Time        `json:"fetchedAt"`
	ExpiresAt time.Time        `json:"expiresAt"`
	Stale     bool             `json:"stale,omitempty"`
	Days      []sportsEventDay `json:"days"`
}

type eventsCacheEntry struct {
	feed       sportsEventsFeed
	fetchedAt  time.Time
	expiresAt  time.Time
	staleUntil time.Time
}

type eventsFlight struct {
	done  chan struct{}
	entry *eventsCacheEntry
	err   error
}

type eventsService struct {
	url          string
	client       *http.Client
	mu           sync.Mutex
	cached       *eventsCacheEntry
	flight       *eventsFlight
	failureUntil time.Time
	lastFailure  error
}

func newEventsService(cfg Config) *eventsService {
	sourceURL := strings.TrimSpace(cfg.EventsURL)
	if sourceURL == "" {
		sourceURL = eventsSourceURL
	}
	client := cfg.HTTPClient
	if client == nil {
		client = newEventsHTTPClient()
	}
	return &eventsService{url: sourceURL, client: client}
}

func newEventsHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 12 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			return dialPublicHostWithPorts(ctx, network, host, port, nil, resolvePublicHost, dialer.DialContext)
		},
	}
	return &http.Client{Transport: transport, Timeout: eventsFetchTimeout, CheckRedirect: externalEPGCheckRedirect}
}

func (s *eventsService) staleLocked(now time.Time, fallback error) (sportsEventsFeed, time.Time, time.Time, bool, error) {
	if entry := s.cached; entry != nil && now.Before(entry.staleUntil) {
		return entry.feed, entry.fetchedAt, entry.expiresAt, true, nil
	}
	if fallback == nil {
		fallback = errEventsUnavailable
	}
	return sportsEventsFeed{}, time.Time{}, time.Time{}, false, fallback
}

func (s *eventsService) get(ctx context.Context) (sportsEventsFeed, time.Time, time.Time, bool, error) {
	now := time.Now()
	s.mu.Lock()
	if entry := s.cached; entry != nil && now.Before(entry.expiresAt) {
		feed, fetchedAt, expiresAt := entry.feed, entry.fetchedAt, entry.expiresAt
		s.mu.Unlock()
		return feed, fetchedAt, expiresAt, false, nil
	}
	if !s.failureUntil.IsZero() && now.Before(s.failureUntil) {
		feed, fetchedAt, expiresAt, stale, err := s.staleLocked(now, s.lastFailure)
		s.mu.Unlock()
		return feed, fetchedAt, expiresAt, stale, err
	}
	if flight := s.flight; flight != nil {
		s.mu.Unlock()
		select {
		case <-flight.done:
		case <-ctx.Done():
			return sportsEventsFeed{}, time.Time{}, time.Time{}, false, ctx.Err()
		}
		s.mu.Lock()
		entry, flightErr := flight.entry, flight.err
		if flightErr == nil && entry != nil {
			s.mu.Unlock()
			return entry.feed, entry.fetchedAt, entry.expiresAt, false, nil
		}
		feed, fetchedAt, expiresAt, stale, err := s.staleLocked(time.Now(), flightErr)
		s.mu.Unlock()
		return feed, fetchedAt, expiresAt, stale, err
	}
	flight := &eventsFlight{done: make(chan struct{})}
	s.flight = flight
	s.mu.Unlock()

	fetchCtx, cancel := context.WithTimeout(context.Background(), eventsFetchTimeout)
	feed, err := s.fetch(fetchCtx)
	cancel()
	completed := time.Now()

	s.mu.Lock()
	if err == nil {
		entry := &eventsCacheEntry{
			feed:       feed,
			fetchedAt:  completed,
			expiresAt:  completed.Add(eventsCacheTTL),
			staleUntil: completed.Add(eventsStaleTTL),
		}
		s.cached = entry
		s.failureUntil = time.Time{}
		s.lastFailure = nil
		flight.entry, flight.err = entry, nil
		s.flight = nil
		close(flight.done)
		s.mu.Unlock()
		return entry.feed, entry.fetchedAt, entry.expiresAt, false, nil
	}
	s.failureUntil = completed.Add(eventsFailureCooldown)
	s.lastFailure = err
	flight.err = err
	s.flight = nil
	close(flight.done)
	feed, fetchedAt, expiresAt, stale, staleErr := s.staleLocked(completed, err)
	s.mu.Unlock()
	return feed, fetchedAt, expiresAt, stale, staleErr
}

func (s *eventsService) fetch(ctx context.Context) (sportsEventsFeed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return sportsEventsFeed{}, errEventsUnavailable
	}
	req.Header.Set("User-Agent", eventsUserAgent)
	req.Header.Set("Accept", eventsRequestAccept)
	req.Header.Set("Accept-Language", eventsRequestAcceptLanguage)
	resp, err := s.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return sportsEventsFeed{}, context.DeadlineExceeded
		}
		return sportsEventsFeed{}, errEventsUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return sportsEventsFeed{}, errEventsUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, eventsMaxSourceBytes+1))
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return sportsEventsFeed{}, context.DeadlineExceeded
		}
		return sportsEventsFeed{}, errEventsUnavailable
	}
	if len(body) > eventsMaxSourceBytes {
		return sportsEventsFeed{}, errEventsTooLarge
	}
	feed, err := parseFutbolEnLaTVHTML(body)
	if err != nil {
		return sportsEventsFeed{}, err
	}
	feed.Source = eventsSourceName
	return feed, nil
}

func isEventAdChannel(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return true
	}
	for _, marker := range []string{"(ver en directo)", "(ver gratis)", "(regístrate)", "(registrate)", "(prueba gratis)", "(acceder)"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	switch lower {
	case "dazn (regístrate)", "amazon prime video (prueba gratis)", "golstadium premium (acceder)", "dazn app gratis (regístrate)", "dazn (ver en directo)":
		return true
	}
	return false
}

func htmlAttr(node *nethtml.Node, key string) string {
	if node == nil {
		return ""
	}
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return attr.Val
		}
	}
	return ""
}

func htmlHasClass(node *nethtml.Node, class string) bool {
	if node == nil {
		return false
	}
	for _, value := range strings.Fields(htmlAttr(node, "class")) {
		if value == class {
			return true
		}
	}
	return false
}

func htmlText(node *nethtml.Node) string {
	if node == nil {
		return ""
	}
	var out strings.Builder
	var walk func(*nethtml.Node)
	walk = func(current *nethtml.Node) {
		if current == nil {
			return
		}
		if current.Type == nethtml.ElementNode {
			switch strings.ToLower(current.Data) {
			case "script", "style":
				return
			case "br":
				out.WriteByte(' ')
				return
			}
		}
		if current.Type == nethtml.TextNode {
			out.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return out.String()
}

func findHTMLElements(root *nethtml.Node, tag string, match func(*nethtml.Node) bool, out *[]*nethtml.Node) {
	if root == nil {
		return
	}
	if root.Type == nethtml.ElementNode && (tag == "" || strings.EqualFold(root.Data, tag)) && (match == nil || match(root)) {
		*out = append(*out, root)
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		findHTMLElements(child, tag, match, out)
	}
}

func firstHTMLElement(root *nethtml.Node, tag string, match func(*nethtml.Node) bool) *nethtml.Node {
	var nodes []*nethtml.Node
	findHTMLElements(root, tag, match, &nodes)
	if len(nodes) == 0 {
		return nil
	}
	return nodes[0]
}

func directChildElements(root *nethtml.Node, tag string) []*nethtml.Node {
	if root == nil {
		return nil
	}
	nodes := make([]*nethtml.Node, 0, 6)
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == nethtml.ElementNode && strings.EqualFold(child.Data, tag) {
			nodes = append(nodes, child)
		}
	}
	return nodes
}

func findDirectCellByClass(cells []*nethtml.Node, class string) *nethtml.Node {
	for _, cell := range cells {
		if htmlHasClass(cell, class) {
			return cell
		}
	}
	return nil
}

func parseEventDate(day, month, year string) (string, bool) {
	parsed, err := time.Parse("02/01/2006", day+"/"+month+"/"+year)
	if err != nil || parsed.Year() < 2000 || parsed.Year() > 2100 {
		return "", false
	}
	return parsed.Format("2006-01-02"), true
}

func extractEventTeamName(cell *nethtml.Node) string {
	if cell == nil {
		return ""
	}
	var spans []*nethtml.Node
	findHTMLElements(cell, "span", func(node *nethtml.Node) bool { return htmlAttr(node, "title") != "" }, &spans)
	for _, span := range spans {
		if name := cleanEventText(htmlAttr(span, "title"), 120); name != "" {
			return name
		}
	}
	var images []*nethtml.Node
	findHTMLElements(cell, "img", nil, &images)
	for _, image := range images {
		for _, attr := range []string{"alt", "title"} {
			if name := cleanEventText(htmlAttr(image, attr), 120); name != "" {
				return name
			}
		}
	}
	return cleanEventText(htmlText(cell), 120)
}

func eventDetails(details *nethtml.Node) (sport, competition, stage string) {
	sport = "Otros"
	if details == nil {
		return sport, "", ""
	}
	var images []*nethtml.Node
	findHTMLElements(details, "img", nil, &images)
	for _, image := range images {
		if category := cleanEventText(htmlAttr(image, "alt"), 60); category != "" {
			sport = category
			break
		}
	}
	var labels []*nethtml.Node
	findHTMLElements(details, "label", nil, &labels)
	for _, label := range labels {
		value := htmlAttr(label, "title")
		if strings.TrimSpace(value) == "" {
			value = htmlText(label)
		}
		if competition = cleanEventText(value, 180); competition != "" {
			break
		}
	}
	var containers []*nethtml.Node
	findHTMLElements(details, "span", func(node *nethtml.Node) bool { return htmlHasClass(node, "ajusteDoslineas") }, &containers)
	if len(containers) > 0 {
		container := containers[0]
		var titles []*nethtml.Node
		findHTMLElements(container, "span", func(node *nethtml.Node) bool {
			return node != container && strings.TrimSpace(htmlAttr(node, "title")) != ""
		}, &titles)
		if len(titles) > 0 {
			stage = cleanEventText(htmlAttr(titles[0], "title"), 160)
			if stage == "" {
				stage = cleanEventText(htmlText(titles[0]), 160)
			}
		}
		if competition == "" {
			competition = cleanEventText(htmlAttr(container, "title"), 180)
		}
	}
	if competition == "" {
		competition = cleanEventText(htmlText(details), 180)
	}
	return sport, competition, stage
}

func parseSportsEventRow(cells []*nethtml.Node, date string, catalog *eventChannelCatalog) (sportsEvent, bool) {
	hourCell := findDirectCellByClass(cells, "hora")
	if hourCell == nil {
		return sportsEvent{}, false
	}
	rawTime := cleanEventText(htmlText(hourCell), 16)
	timeMatch := eventTimePattern.FindStringSubmatch(rawTime)
	if len(timeMatch) != 3 {
		return sportsEvent{}, false
	}
	hour, minute := 0, 0
	_, _ = fmt.Sscanf(timeMatch[1], "%d", &hour)
	_, _ = fmt.Sscanf(timeMatch[2], "%d", &minute)
	eventTime := fmt.Sprintf("%02d:%02d", hour, minute)

	detailsCell := findDirectCellByClass(cells, "detalles")
	sport, competition, stage := eventDetails(detailsCell)
	teams := ""
	localCell := findDirectCellByClass(cells, "local")
	visitorCell := findDirectCellByClass(cells, "visitante")
	if localCell != nil || visitorCell != nil {
		local, visitor := extractEventTeamName(localCell), extractEventTeamName(visitorCell)
		switch {
		case local != "" && visitor != "":
			teams = local + " vs " + visitor
		case local != "":
			teams = local
		case visitor != "":
			teams = visitor
		}
	}
	if teams == "" && len(cells) > 2 {
		teams = cleanEventText(htmlText(cells[2]), 240)
	}
	if teams == "" {
		return sportsEvent{}, false
	}

	channelsCell := findDirectCellByClass(cells, "canales")
	if channelsCell == nil && len(cells) > 1 {
		channelsCell = cells[len(cells)-1]
	}
	channels := make([]sportsEventChannel, 0, 4)
	seenGroups := map[string]struct{}{}
	if channelsCell != nil {
		var listItems []*nethtml.Node
		findHTMLElements(channelsCell, "li", nil, &listItems)
		for _, item := range listItems {
			raw := htmlAttr(item, "title")
			if strings.TrimSpace(raw) == "" {
				raw = htmlText(item)
			}
			raw = cleanEventText(raw, 200)
			if isEventAdChannel(raw) {
				continue
			}
			channel, ok := catalog.mapSourceChannel(raw)
			if !ok || channel.GroupKey == "" {
				continue
			}
			if _, exists := seenGroups[channel.GroupKey]; exists {
				continue
			}
			seenGroups[channel.GroupKey] = struct{}{}
			channels = append(channels, channel)
			if len(channels) >= eventsMaxChannelsPerEvent {
				break
			}
		}
	}
	if preferences := catalog.ufcPreferredChannels(competition, sport, teams); len(preferences) > 0 {
		for _, preference := range preferences {
			channel, ok := catalog.mapSourceChannel(preference)
			if !ok || channel.GroupKey == "" {
				continue
			}
			if _, exists := seenGroups[channel.GroupKey]; exists {
				continue
			}
			seenGroups[channel.GroupKey] = struct{}{}
			channels = append(channels, channel)
			if len(channels) >= eventsMaxChannelsPerEvent {
				break
			}
		}
	}
	if len(channels) == 0 {
		return sportsEvent{}, false
	}

	hash := sha256.Sum256([]byte(strings.Join([]string{date, eventTime, teams, competition, stage, sport}, "\x1f")))
	event := sportsEvent{
		ID:               hex.EncodeToString(hash[:12]),
		Date:             date,
		Time:             eventTime,
		Sport:            sport,
		Competition:      competition,
		CompetitionStage: stage,
		Teams:            teams,
		Channels:         channels,
	}
	return event, true
}

func parseFutbolEnLaTVHTML(body []byte) (sportsEventsFeed, error) {
	if len(body) == 0 {
		return sportsEventsFeed{}, errEventsMalformed
	}
	document, err := nethtml.Parse(bytes.NewReader(body))
	if err != nil {
		return sportsEventsFeed{}, errEventsMalformed
	}
	var tables []*nethtml.Node
	findHTMLElements(document, "table", func(node *nethtml.Node) bool { return htmlHasClass(node, "tablaPrincipal") }, &tables)
	if len(tables) == 0 {
		return sportsEventsFeed{}, errEventsMalformed
	}
	catalog := eventChannelCatalogInstance()
	daysByDate := map[string]*sportsEventDay{}
	rowCount := 0
	for _, table := range tables {
		var rows []*nethtml.Node
		findHTMLElements(table, "tr", nil, &rows)
		currentDate := ""
		for _, row := range rows {
			rowCount++
			if rowCount > eventsMaxRows {
				return sportsEventsFeed{}, errEventsTooLarge
			}
			cells := directChildElements(row, "td")
			if len(cells) == 0 {
				continue
			}
			if match := eventDatePattern.FindStringSubmatch(cleanEventText(htmlText(cells[0]), 120)); len(match) == 4 {
				if date, valid := parseEventDate(match[1], match[2], match[3]); valid {
					currentDate = date
					if _, exists := daysByDate[date]; !exists {
						daysByDate[date] = &sportsEventDay{Date: date, Events: make([]sportsEvent, 0, 8)}
					}
					continue
				}
			}
			if currentDate == "" {
				continue
			}
			event, ok := parseSportsEventRow(cells, currentDate, catalog)
			if !ok {
				continue
			}
			day := daysByDate[currentDate]
			if len(day.Events) >= eventsMaxEventsPerDay {
				return sportsEventsFeed{}, errEventsTooLarge
			}
			day.Events = append(day.Events, event)
		}
	}
	if len(daysByDate) == 0 {
		return sportsEventsFeed{}, errEventsMalformed
	}
	dates := make([]string, 0, len(daysByDate))
	for date := range daysByDate {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	if len(dates) > eventsMaxDays {
		dates = dates[:eventsMaxDays]
	}
	days := make([]sportsEventDay, 0, len(dates))
	for _, date := range dates {
		day := daysByDate[date]
		sort.SliceStable(day.Events, func(i, j int) bool {
			if day.Events[i].Time == day.Events[j].Time {
				return day.Events[i].ID < day.Events[j].ID
			}
			return day.Events[i].Time < day.Events[j].Time
		})
		days = append(days, *day)
	}
	return sportsEventsFeed{Source: eventsSourceName, Days: days}, nil
}

func (a *API) eventsProviderCandidates(ctx context.Context, src *source, generation int64) ([]eventProviderCandidate, error) {
	catalog := eventChannelCatalogInstance()
	if a.cfg.DB == nil {
		a.private.mu.Lock()
		entries := make([]CatalogItem, 0)
		for _, item := range a.private.authorized[src.ID] {
			if item.Kind == "live" {
				entries = append(entries, item)
			}
		}
		a.private.mu.Unlock()
		sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
		candidates := make([]eventProviderCandidate, 0, len(entries))
		for _, item := range entries {
			candidates = append(candidates, eventProviderCandidate{item: item})
		}
		return candidates, nil
	}
	patterns := catalog.providerPatterns
	if len(patterns) == 0 {
		return nil, nil
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT e.id,e.title,COALESCE(e.category_id,''),COALESCE(e.language,''),COALESCE(e.content_key,''),(e.image_ciphertext IS NOT NULL),COALESCE(c.name,'')
FROM source_catalog_state s
JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation AND e.kind='live'
LEFT JOIN source_catalog_categories c ON c.source_id=e.source_id AND c.generation=e.generation AND c.kind='live' AND c.id=e.category_id
WHERE s.source_id=$1 AND s.active_generation=$2 AND s.active_generation>0
  AND COALESCE(e.title_search,'') LIKE ANY($3::text[])
ORDER BY e.id
LIMIT $4`, src.ID, generation, patterns, eventsMaxProviderCandidates)
	if err != nil {
		return nil, errSourceStore
	}
	defer rows.Close()
	candidates := make([]eventProviderCandidate, 0, 256)
	for rows.Next() {
		var id, title, categoryID, language, contentKey, categoryName string
		var hasImage bool
		if err := rows.Scan(&id, &title, &categoryID, &language, &contentKey, &hasImage, &categoryName); err != nil {
			return nil, errSourceStore
		}
		item := CatalogItem{
			ID:           id,
			Title:        title,
			Kind:         "live",
			CategoryID:   categoryID,
			CategoryName: categoryName,
			Language:     language,
			ContentKey:   contentKey,
		}
		if hasImage {
			item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/live/%s", url.PathEscape(src.ID), url.PathEscape(id))
		}
		candidates = append(candidates, eventProviderCandidate{item: item, categoryName: categoryName})
	}
	if err := rows.Err(); err != nil {
		return nil, errSourceStore
	}
	return candidates, nil
}

func (a *API) getSportsEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	var generation int64
	if a.cfg.DB != nil {
		current, err := a.private.activeGeneration(r.Context(), src.ID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el catálogo de la fuente.")
			return
		}
		if current == 0 {
			writeError(w, http.StatusServiceUnavailable, "CATALOG_NOT_READY", "El catálogo se está preparando.")
			return
		}
		generation = current
	}
	feed, fetchedAt, expiresAt, stale, err := a.events.get(r.Context())
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, "EVENTS_TIMEOUT", "Los eventos tardaron demasiado en responder.")
			return
		}
		writeError(w, http.StatusBadGateway, "EVENTS_UNAVAILABLE", "No se pudieron cargar los eventos. Inténtalo de nuevo.")
		return
	}
	candidates, err := a.eventsProviderCandidates(r.Context(), src, generation)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar los canales de la fuente.")
		return
	}
	resolved := eventChannelCatalogInstance().resolveProviderChannelVariants(candidates)
	response := sportsEventsResponse{
		Source:    feed.Source,
		FetchedAt: fetchedAt,
		ExpiresAt: expiresAt,
		Stale:     stale,
		Days:      make([]sportsEventDay, 0, len(feed.Days)),
	}
	for _, day := range feed.Days {
		outDay := sportsEventDay{Date: day.Date, Events: make([]sportsEvent, 0, len(day.Events))}
		for _, event := range day.Events {
			outEvent := event
			outEvent.Channels = make([]sportsEventChannel, len(event.Channels))
			for index, channel := range event.Channels {
				outChannel := channel
				if variants := resolved[channel.GroupKey]; len(variants) > 0 {
					best := variants[0]
					outChannel.Provider = &best
					outChannel.Variants = append([]CatalogItem(nil), variants...)
				}
				outEvent.Channels[index] = outChannel
			}
			outDay.Events = append(outDay.Events, outEvent)
		}
		response.Days = append(response.Days, outDay)
	}
	writeJSON(w, http.StatusOK, response)
}
