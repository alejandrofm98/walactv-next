package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"
)

const (
	externalEPGMaxFeeds             = 8
	externalEPGFetchTimeout         = 120 * time.Second
	externalEPGMaxCompressedBytes   = 64 << 20
	externalEPGMaxXMLBytes          = 256 << 20
	externalEPGMaxChannels          = 50_000
	externalEPGMaxPrograms          = 500_000
	externalEPGProgramPastKeep      = 24 * time.Hour
	externalEPGProgramFutureKeep    = 14 * 24 * time.Hour
	externalEPGRefreshInterval      = 6 * time.Hour
	externalEPGRetryInterval        = 15 * time.Minute
	externalEPGCheckInterval        = 15 * time.Minute
	externalEPGGuidePastWindow      = 24 * time.Hour
	externalEPGGuideFutureWindow    = 24 * time.Hour
	externalEPGGuideRowLimit        = 512
	externalEPGTitleRuneLimit       = 240
	externalEPGDescriptionRuneLimit = 600
	externalEPGChannelIDByteLimit   = 160
	externalEPGBatchInsertChunk     = 500
	externalEPGStatusTimeout        = 5 * time.Second
)

var (
	errExternalEPGTooLarge  = errors.New("external epg too large")
	errExternalEPGMalformed = errors.New("external epg malformed")
)

type externalEPGDocument struct {
	ChannelCount int
	Programs     []externalEPGProgram
}

type externalEPGProgram struct {
	ChannelKey  string
	StartsAt    time.Time
	EndsAt      time.Time
	Title       string
	Description string
}

type externalEPGXMLProgram struct {
	Channel     string `xml:"channel,attr"`
	Start       string `xml:"start,attr"`
	Stop        string `xml:"stop,attr"`
	Title       string `xml:"title"`
	Description string `xml:"desc"`
}

// ParseEPGURLs validates the optional operator-configured XMLTV feed list.
// Credentials in URLs are rejected; query tokens remain allowed because
// several public guide providers use them. The values are never logged.
func ParseEPGURLs(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	seen := make(map[string]struct{})
	urls := make([]string, 0, 2)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parsed, err := url.Parse(entry)
		if err != nil || !validExternalEPGURL(parsed) {
			return nil, errors.New("invalid EPG URL")
		}
		if _, exists := seen[entry]; exists {
			continue
		}
		seen[entry] = struct{}{}
		urls = append(urls, entry)
		if len(urls) > externalEPGMaxFeeds {
			return nil, errors.New("too many EPG URLs")
		}
	}
	return urls, nil
}

func validExternalEPGURL(u *url.URL) bool {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawFragment != "" || strings.Contains(u.Hostname(), "%") {
		return false
	}
	if len(u.String()) > 2048 {
		return false
	}
	port := u.Port()
	if port == "" {
		return true
	}
	return (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")
}

func externalEPGFeedKey(rawURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawURL)))
	return hex.EncodeToString(sum[:])
}

func externalEPGFeedKeys(urls []string) []string {
	keys := make([]string, 0, len(urls))
	for _, rawURL := range urls {
		keys = append(keys, externalEPGFeedKey(rawURL))
	}
	return keys
}

func normalizeEPGChannelID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > externalEPGChannelIDByteLimit || !utf8.ValidString(value) {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return value
}

// canonicalEPGChannelID folds case, accents, punctuation, plus signs and the
// legacy M+/MPlus prefix so provider ids and XMLTV ids meet at one stable key.
func canonicalEPGChannelID(value string) string {
	normalized := normalizeCatalogSearch(value)
	normalized = strings.ReplaceAll(normalized, " ", "")
	if strings.HasPrefix(normalized, "mplus") {
		normalized = "m" + normalized[len("mplus"):]
	}
	if len(normalized) > externalEPGChannelIDByteLimit {
		return ""
	}
	return normalized
}

// Aliases bridge legacy provider ids that differ from the feed's channel ids
// beyond case, accents, punctuation and M+/MPlus. Keys and targets are both
// canonicalized below, so lookup always uses the same canonical namespace as
// the stored XMLTV programmes.
var externalEPGRawAliases = map[string]string{
	"CanalAndalucia.es":      "CanalSurAndalucia.es",
	"CastillalaManchaTV.es":  "CMM.es",
	"CazaPesca.es":           "CazayPesca.es",
	"ClanTVE.es":             "Clan.es",
	"clantve.es":             "Clan.es",
	"canalhollywood.es":      "Hollywood.es",
	"NationalGeographic.es":  "NatGeo.es",
	"cazapesca.es":           "CazayPesca.es",
	"DAZNF14K.es":            "DAZNF1.es",
	"MovistarAccion.es":      "M+Accion.es",
	"MovistarCine.es":        "M+Estrenos.es",
	"MovistarCineEspanol.es": "MPlusCineEspanol.es",
	"MovistarClasicos.es":    "M+Clasicos.es",
	"movistarclasicos.es":    "M+Clasicos.es",
	"MovistarComedia.es":     "M+Comedia.es",
	"MovistarDeportes1.es":   "M+Deportes1.es",
	"MovistarDeportes2.es":   "M+Deportes2.es",
	"MovistarDeportes3.es":   "M+Deportes3.es",
	"MovistarDrama.es":       "M+Drama.es",
	"MovistarSeries1.es":     "M+Hits.es",
	"movistarseries.es":      "M+Series.es",
	"NavarraTV.es":           "NavarraTelevision.es",
	"TV3Catalunya.es":        "TV3Cat.es",
	"TVGalicia.es":           "TVG-TVGalicia.es",
	"tvgalicia.es":           "TVG-TVGalicia.es",
	"crimeinvestigation.es":  "Crimen+Investigacion.es",
	"dkissalt.es":            "DKISS.es",
	"mezzolivehd.es":         "MezzoLive.es",
	"mlaliga1.es":            "mlaliga.es",
	"MPlusLaligaTV2.es":      "mlaliga2.es",
	"MPlusLaligaTV4.es":      "mlaliga4.es",
	"mlaligauhd.es":          "mlaliga.es",
	"mlaligahypermotion.es":  "laligatvhypermotion.es",
	"mlaligahypermotion2.es": "laligatvhypermotion2.es",
	"mlaligahypermotion3.es": "laligatvhypermotion3.es",
	"mligadecampeones1.es":   "M+LigadeCampeones.es",
	"moviestardrama.es":      "M+Drama.es",
	"movistardcine.es":       "MPlusCineEspanol.es",
	"movistardeportes.es":    "mdeportes1.es",
	"movistarestrenos.es":    "M+Estrenos.es",
	"movistarestrenos2.es":   "M+Estrenos.es",
	"movistargolf2.es":       "M+Golf2.es",
	"mplusellasv.es":         "MovistarEllasVamos.es",
	"mplusorginales.es":      "M+Originales.es",
	"sundance.es":            "sundancetv.es",
}

var externalEPGCanonicalAliases = func() map[string]string {
	out := make(map[string]string, len(externalEPGRawAliases))
	for from, to := range externalEPGRawAliases {
		source, target := canonicalEPGChannelID(from), canonicalEPGChannelID(to)
		if source != "" && target != "" {
			out[source] = target
		}
	}
	return out
}()

func externalEPGLookupKey(epgID string) string {
	key := canonicalEPGChannelID(epgID)
	if key == "" {
		return ""
	}
	if target, ok := externalEPGCanonicalAliases[key]; ok {
		return target
	}
	return key
}

// Some Xtream panels omit or reuse epg_channel_id for Spanish channels even
// when the external feed publishes their schedule. Match only well-known
// peninsular names under Spanish operator prefixes and prefer that explicit
// mapping, so foreign channels with similar names never borrow another
// country's programming.
var externalEPGTitlePrefixes = map[string]struct{}{
	"es": {}, "av": {}, "tv": {}, "go": {}, "m+": {}, "mplus": {},
	"tf": {}, "prime": {}, "player": {}, "atres": {}, "4k": {}, "8k": {},
	"vo": {},
}

const externalEPGTitlePrefixSQL = `^(es|av|tv|go|m\+|mplus|tf|prime|player|atres|4k|8k|vo):`

var externalEPGTitleKeys = map[string]string{
	"24h":                      "24horases",
	"24h tve":                  "24horases",
	"7rm":                      "7tvregionmurciaes",
	"antena 3":                 "antena3es",
	"aragon tv":                "aragontves",
	"aragon tv int":            "aragontvintes",
	"aragontv":                 "aragontves",
	"atreseries":               "atreserieses",
	"a3series":                 "atreserieses",
	"axn":                      "axnes",
	"axn movies":               "axnmovieses",
	"bemad":                    "bemades",
	"boing":                    "boinges",
	"calle 13":                 "calle13es",
	"canal cocina":             "canalcocinaes",
	"canal decasa":             "canaldecasaes",
	"canal extremadura":        "canalextremaduraes",
	"canal historia":           "canalhistoriaes",
	"canal hollywood":          "hollywoodes",
	"hollywood":                "hollywoodes",
	"canal sur":                "canalsurandaluciaes",
	"canal sur 2":              "canalsur2es",
	"canal sur andalucia":      "canalsurandaluciaes",
	"canal sur andalucia 2":    "canalsur2es",
	"clan":                     "clanes",
	"clan tv":                  "clanes",
	"clan tve":                 "clanes",
	"clantve":                  "clanes",
	"cmm":                      "cmmes",
	"cmmtv":                    "cmmes",
	"cosmo":                    "cosmoes",
	"cuatro":                   "cuatroes",
	"decasa":                   "canaldecasaes",
	"divinity":                 "divinityes",
	"dkiss":                    "dkisses",
	"dmax":                     "dmaxes",
	"energy":                   "energyes",
	"escapa tv":                "escapatveses",
	"esport3":                  "esport3es",
	"etb 1":                    "etb1es",
	"etb 2":                    "etb2es",
	"extremadura sat":          "canalextremadurasates",
	"dazn f1":                  "daznf1es",
	"dazn la liga":             "daznlaligaes",
	"dazn la liga 1":           "daznlaligaes",
	"dazn laliga":              "daznlaligaes",
	"dazn la liga 2":           "daznlaliga2es",
	"dazn laliga 2":            "daznlaliga2es",
	"fdf":                      "fdfes",
	"gol":                      "golplayes",
	"gol play":                 "golplayes",
	"gol tv":                   "golplayes",
	"castilla la mancha tv":    "cmmes",
	"historia":                 "historiaes",
	"ib3":                      "ib3es",
	"la 1":                     "la1es",
	"la 2":                     "la2es",
	"la otra":                  "laotraes",
	"la septima":               "laseptimaes",
	"la sexta":                 "lasextaes",
	"m accion":                 "macciones",
	"movistar accion":          "macciones",
	"m cine":                   "mcineespanoles",
	"m cine espanol":           "mcineespanoles",
	"m cine n":                 "mcineespanoles",
	"movistar cine":            "mcineespanoles",
	"movistar cine espanol":    "mcineespanoles",
	"m clasicos":               "mclasicoses",
	"m classicos":              "mclasicoses",
	"movistar clasicos":        "mclasicoses",
	"m comedia":                "mcomediaes",
	"movistar comedia":         "mcomediaes",
	"m deportes":               "mdeportes1es",
	"m deportes 1":             "mdeportes1es",
	"m deportes 2":             "mdeportes2es",
	"m deportes 3":             "mdeportes3es",
	"m deportes 4":             "mdeportes4es",
	"m deportes 5":             "mdeportes5es",
	"m deportes 6":             "mdeportes6es",
	"m deportes 7":             "mdeportes7es",
	"movistar deportes":        "mdeportes1es",
	"movistar deportes 1":      "mdeportes1es",
	"movistar deportes 2":      "mdeportes2es",
	"movistar deportes 3":      "mdeportes3es",
	"movistar deportes 4":      "mdeportes4es",
	"movistar deportes 5":      "mdeportes5es",
	"movistar deportes 6":      "mdeportes6es",
	"movistar deportes 7":      "mdeportes7es",
	"m drama":                  "mdramaes",
	"movistar drama":           "mdramaes",
	"m estrenos":               "mestrenoses",
	"movistar estrenos":        "mestrenoses",
	"m golf":                   "movistargolfes",
	"m golf 2":                 "mgolf2es",
	"movistar golf":            "movistargolfes",
	"m hits":                   "mhitses",
	"movistar hits":            "mhitses",
	"m laliga":                 "mlaligaes",
	"m laliga 1":               "mlaligaes",
	"m laliga 2":               "mlaliga2es",
	"m laliga 3":               "mlaliga3es",
	"m laliga 4":               "mlaliga4es",
	"m laliga tv":              "mlaligaes",
	"m laliga tv 2":            "mlaliga2es",
	"m laliga tv 3":            "mlaliga3es",
	"m laliga tv 4":            "mlaliga4es",
	"movistar laliga":          "mlaligaes",
	"movistar laliga 1":        "mlaligaes",
	"movistar laliga 2":        "mlaliga2es",
	"movistar laliga 3":        "mlaliga3es",
	"movistar laliga 4":        "mlaliga4es",
	"m lcampeones":             "mligadecampeoneses",
	"m liga campeones":         "mligadecampeoneses",
	"m liga campeones1":        "mligadecampeoneses",
	"m liga de campeones":      "mligadecampeoneses",
	"m laliga de campeones 1":  "mligadecampeoneses",
	"m laliga de campeones 2":  "mligadecampeones2es",
	"m laliga de campeones 3":  "mligadecampeones3es",
	"m laliga de campeones 4":  "mligadecampeones4es",
	"m laliga de campeones 5":  "mligadecampeones5es",
	"m laliga de campeones 6":  "mligadecampeones6es",
	"m laliga de campeones 7":  "mligadecampeones7es",
	"m laliga de campeones 8":  "mligadecampeones8es",
	"m laliga de campeones 9":  "mligadecampeones9es",
	"m laliga de campeones 10": "mligadecampeones10es",
	"m laliga de campeones 11": "mligadecampeones11es",
	"m laliga de campeones 12": "mligadecampeones12es",
	"m laliga de campeones 13": "mligadecampeones13es",
	"m liga de campeones 2":    "mligadecampeones2es",
	"m liga de campeones 3":    "mligadecampeones3es",
	"m liga de campeones 4":    "mligadecampeones4es",
	"m liga de campeones 5":    "mligadecampeones5es",
	"m liga de campeones 6":    "mligadecampeones6es",
	"m liga de campeones 7":    "mligadecampeones7es",
	"m liga de campeones 8":    "mligadecampeones8es",
	"m liga de campeones 9":    "mligadecampeones9es",
	"m liga de campeones 10":   "mligadecampeones10es",
	"m liga de campeones 11":   "mligadecampeones11es",
	"m liga de campeones 12":   "mligadecampeones12es",
	"m liga de campeones 13":   "mligadecampeones13es",
	"m liga campeones 2":       "mligadecampeones2es",
	"m liga campeones 3":       "mligadecampeones3es",
	"m liga campeones 4":       "mligadecampeones4es",
	"m liga campeones 5":       "mligadecampeones5es",
	"m liga campeones 6":       "mligadecampeones6es",
	"m liga campeones 7":       "mligadecampeones7es",
	"m liga campeones 8":       "mligadecampeones8es",
	"m liga campeones 9":       "mligadecampeones9es",
	"m liga campeones 10":      "mligadecampeones10es",
	"m liga campeones 11":      "mligadecampeones11es",
	"m liga campeones 12":      "mligadecampeones12es",
	"m liga campeones 13":      "mligadecampeones13es",
	"m liga campeones2":        "mligadecampeones2es",
	"m liga campeones3":        "mligadecampeones3es",
	"m liga campeones4":        "mligadecampeones4es",
	"m liga campeones5":        "mligadecampeones5es",
	"m liga campeones6":        "mligadecampeones6es",
	"m liga campeones7":        "mligadecampeones7es",
	"m liga campeones8":        "mligadecampeones8es",
	"m liga campeones9":        "mligadecampeones9es",
	"m liga campeones10":       "mligadecampeones10es",
	"m liga campeones11":       "mligadecampeones11es",
	"m liga campeones12":       "mligadecampeones12es",
	"m liga campeones13":       "mligadecampeones13es",
	"m lcampeones 2":           "mligadecampeones2es",
	"m lcampeones 3":           "mligadecampeones3es",
	"mega":                     "megaes",
	"moto adv":                 "motoadves",
	"national geographic":      "natgeoes",
	"navarra tv":               "navarratelevisiones",
	"negocios tv":              "negociostves",
	"nova":                     "novaes",
	"real madrid tv":           "realmadridtves",
	"m series":                 "mserieses",
	"movistar series":          "mserieses",
	"somos":                    "somoses",
	"sundance tv":              "sundancetves",
	"surf channel":             "surfchanneles",
	"syfy":                     "syfyes",
	"syfy vos":                 "syfyes",
	"tdp":                      "tdpes",
	"tele madrid":              "telemadrides",
	"teledeporte":              "teledeportees",
	"telecinco":                "telecincoes",
	"telemadrid":               "telemadrides",
	"trece":                    "13tves",
	"trece tv":                 "13tves",
	"tv canaria":               "tvcanariaes",
	"tv galicia":               "tvgtvgaliciaes",
	"tv3":                      "tv3cates",
	"tv3 cataluna":             "tv3cates",
	"tvg":                      "tvgtvgaliciaes",
	"u beat":                   "ubeates",
	"ubeat":                    "ubeates",
	"xtrm":                     "xtrmes",
	"apunt":                    "apuntes",
}

var externalEPGTitleQualityTokens = map[string]struct{}{
	"sd": {}, "hd": {}, "fhd": {}, "uhd": {}, "4k": {}, "8k": {},
	"raw": {}, "3840p": {}, "2160p": {}, "1080p": {}, "720p": {},
	"hevc": {}, "h264": {}, "h265": {}, "hdr": {}, "dv": {},
}

func normalizeEPGTitleTokens(value string) []string {
	value = norm.NFD.String(strings.ToLower(strings.TrimSpace(value)))
	tokens := make([]string, 0, 8)
	var token strings.Builder
	flush := func() {
		if token.Len() > 0 {
			tokens = append(tokens, token.String())
			token.Reset()
		}
	}
	for _, r := range value {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Lm, r) || unicode.Is(unicode.No, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			token.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	for len(tokens) > 0 {
		if _, quality := externalEPGTitleQualityTokens[tokens[len(tokens)-1]]; !quality {
			break
		}
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

// externalEPGTitleLookupKey derives a feed key for channels whose provider
// listing has no epg_channel_id. Titles from non-Spanish prefixes are never
// considered, and only exact normalized base names in the table match.
func externalEPGTitleLookupKey(title string) string {
	title = strings.TrimSpace(title)
	colon := strings.Index(title, ":")
	if colon <= 0 || colon > 16 {
		return ""
	}
	prefix := strings.ToLower(strings.TrimSpace(title[:colon]))
	if _, allowed := externalEPGTitlePrefixes[prefix]; !allowed {
		return ""
	}
	tokens := normalizeEPGTitleTokens(title[colon+1:])
	if len(tokens) == 0 {
		return ""
	}
	key := externalEPGTitleKeys[strings.Join(tokens, " ")]
	if key == "" {
		return ""
	}
	return key
}

// externalEPGChannelKey prefers the closed Spanish title map over provider
// epg_channel_id values, which are inconsistent across duplicate qualities.
func externalEPGChannelKey(title, epgID string) string {
	if key := externalEPGTitleLookupKey(title); key != "" {
		return key
	}
	return externalEPGLookupKey(epgID)
}

func parseXMLTVTimestamp(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 40 {
		return time.Time{}, false
	}
	for _, layout := range []string{"20060102150405 -0700", "20060102150405 -07:00", time.RFC3339Nano} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC(), true
		}
	}
	return time.Time{}, false
}

func sanitizeExternalEPGTitle(value string) string {
	if !utf8.ValidString(value) {
		return ""
	}
	var out strings.Builder
	count := 0
	space := false
	for _, r := range value {
		if unicode.IsControl(r) {
			if r == '\n' || r == '\r' || r == '\t' {
				if count > 0 && !space {
					out.WriteByte(' ')
					count++
					space = true
				}
			}
			continue
		}
		if r == ' ' {
			if space {
				continue
			}
			space = true
		} else {
			space = false
		}
		out.WriteRune(r)
		count++
		if count >= externalEPGTitleRuneLimit {
			break
		}
	}
	return strings.TrimSpace(out.String())
}

func sanitizeExternalEPGDescription(value string) string {
	if !utf8.ValidString(value) {
		return ""
	}
	var out strings.Builder
	count := 0
	space := true
	for _, r := range value {
		if unicode.IsControl(r) {
			if r == '\n' || r == '\r' || r == '\t' {
				if count > 0 && !space {
					out.WriteByte(' ')
					count++
					space = true
				}
			}
			continue
		}
		if unicode.IsSpace(r) {
			if space {
				continue
			}
			space = true
			out.WriteByte(' ')
			count++
			continue
		}
		space = false
		out.WriteRune(r)
		count++
		if count >= externalEPGDescriptionRuneLimit {
			break
		}
	}
	return strings.TrimSpace(out.String())
}

type limitedEPGReader struct {
	r   io.Reader
	n   int64
	max int64
}

func (r *limitedEPGReader) Read(p []byte) (int, error) {
	if r.n > r.max {
		return 0, errExternalEPGTooLarge
	}
	remaining := r.max - r.n + 1
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := r.r.Read(p)
	r.n += int64(n)
	if r.n > r.max {
		return n, errExternalEPGTooLarge
	}
	return n, err
}

func parseExternalEPGXMLTV(ctx context.Context, raw []byte, now time.Time) (externalEPGDocument, error) {
	if len(raw) == 0 || int64(len(raw)) > externalEPGMaxCompressedBytes {
		if len(raw) == 0 {
			return externalEPGDocument{}, errExternalEPGMalformed
		}
		return externalEPGDocument{}, errExternalEPGTooLarge
	}
	var reader io.Reader = bytes.NewReader(raw)
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return externalEPGDocument{}, errExternalEPGMalformed
		}
		defer gz.Close()
		reader = gz
	}
	limited := &limitedEPGReader{r: reader, max: externalEPGMaxXMLBytes}
	dec := xml.NewDecoder(limited)
	now = now.UTC()
	oldest := now.Add(-externalEPGProgramPastKeep)
	newest := now.Add(externalEPGProgramFutureKeep)
	channels := make(map[string]struct{})
	programs := make([]externalEPGProgram, 0, 1024)
	for {
		if err := ctx.Err(); err != nil {
			return externalEPGDocument{}, err
		}
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, errExternalEPGTooLarge) || limited.n > limited.max {
				return externalEPGDocument{}, errExternalEPGTooLarge
			}
			if ctx.Err() != nil {
				return externalEPGDocument{}, ctx.Err()
			}
			return externalEPGDocument{}, errExternalEPGMalformed
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "channel":
			for _, attr := range start.Attr {
				if attr.Name.Local == "id" {
					if key := canonicalEPGChannelID(attr.Value); key != "" {
						channels[key] = struct{}{}
						if len(channels) > externalEPGMaxChannels {
							return externalEPGDocument{}, errExternalEPGTooLarge
						}
					}
					break
				}
			}
			if err := dec.Skip(); err != nil {
				if ctx.Err() != nil {
					return externalEPGDocument{}, ctx.Err()
				}
				return externalEPGDocument{}, errExternalEPGMalformed
			}
		case "programme":
			var row externalEPGXMLProgram
			if err := dec.DecodeElement(&row, &start); err != nil {
				if errors.Is(err, errExternalEPGTooLarge) {
					return externalEPGDocument{}, errExternalEPGTooLarge
				}
				if ctx.Err() != nil {
					return externalEPGDocument{}, ctx.Err()
				}
				return externalEPGDocument{}, errExternalEPGMalformed
			}
			channelKey := canonicalEPGChannelID(row.Channel)
			if channelKey == "" {
				continue
			}
			startsAt, ok := parseXMLTVTimestamp(row.Start)
			if !ok {
				continue
			}
			endsAt, ok := parseXMLTVTimestamp(row.Stop)
			if !ok || !endsAt.After(startsAt) || endsAt.Sub(startsAt) > 24*time.Hour {
				continue
			}
			if endsAt.Before(oldest) || startsAt.After(newest) {
				continue
			}
			title := sanitizeExternalEPGTitle(row.Title)
			if title == "" {
				continue
			}
			description := sanitizeExternalEPGDescription(row.Description)
			if len(programs) >= externalEPGMaxPrograms {
				return externalEPGDocument{}, errExternalEPGTooLarge
			}
			programs = append(programs, externalEPGProgram{ChannelKey: channelKey, StartsAt: startsAt, EndsAt: endsAt, Title: title, Description: description})
		}
	}
	return externalEPGDocument{ChannelCount: len(channels), Programs: programs}, nil
}

func newExternalEPGHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			return dialPublicHostWithPorts(ctx, network, host, port, nil, resolvePublicHost, dialer.DialContext)
		},
	}
	return &http.Client{Transport: transport, Timeout: externalEPGFetchTimeout, CheckRedirect: externalEPGCheckRedirect}
}

func externalEPGCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	if len(via) > 3 || req.Method != http.MethodGet || !validExternalEPGURL(req.URL) {
		return errors.New("external EPG redirect rejected")
	}
	first := via[0].URL
	if first == nil || !strings.EqualFold(req.URL.Hostname(), first.Hostname()) || req.URL.Scheme != first.Scheme || externalEPGEffectivePort(req.URL) != externalEPGEffectivePort(first) {
		return errors.New("external EPG redirect rejected")
	}
	return nil
}

func externalEPGEffectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

func (a *API) recordExternalEPGFeedError(feedKey, code string) {
	if a.cfg.DB == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), externalEPGStatusTimeout)
	defer cancel()
	_, _ = a.cfg.DB.Exec(ctx, `INSERT INTO external_epg_feeds(feed_key,attempted_at,error_code,updated_at)
		VALUES($1,now(),$2,now())
		ON CONFLICT(feed_key) DO UPDATE SET attempted_at=now(),error_code=EXCLUDED.error_code,updated_at=now()`, feedKey, code)
}

func (a *API) syncExternalEPGFeed(ctx context.Context, feedURL string) error {
	if a.cfg.DB == nil {
		return errSourceStore
	}
	feedKey := externalEPGFeedKey(feedURL)
	parsedURL, parseErr := url.Parse(feedURL)
	if parseErr != nil || !validExternalEPGURL(parsedURL) {
		a.recordExternalEPGFeedError(feedKey, "malformed_url")
		return errExternalEPGMalformed
	}
	fail := func(code string, cause error) error {
		if errors.Is(ctx.Err(), context.Canceled) {
			return ctx.Err()
		}
		a.recordExternalEPGFeedError(feedKey, code)
		if cause != nil {
			return cause
		}
		return errors.New(code)
	}
	client := a.cfg.HTTPClient
	if client == nil {
		client = newExternalEPGHTTPClient()
	}
	requestCtx, cancel := context.WithTimeout(ctx, externalEPGFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, feedURL, nil)
	if err != nil {
		return fail("malformed_url", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(requestCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			return fail("timeout", err)
		}
		if ctx.Err() != nil {
			return fail("canceled", err)
		}
		return fail("network", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return fail("upstream_http", errors.New("unexpected EPG status"))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, externalEPGMaxCompressedBytes+1))
	if err != nil {
		if errors.Is(requestCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			return fail("timeout", err)
		}
		if ctx.Err() != nil {
			return fail("canceled", err)
		}
		return fail("network", err)
	}
	if int64(len(body)) > externalEPGMaxCompressedBytes {
		return fail("too_large", errExternalEPGTooLarge)
	}
	document, err := parseExternalEPGXMLTV(requestCtx, body, time.Now().UTC())
	if err != nil {
		if errors.Is(err, errExternalEPGTooLarge) {
			return fail("too_large", err)
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(requestCtx.Err(), context.DeadlineExceeded) {
			return fail("timeout", err)
		}
		if ctx.Err() != nil {
			return fail("canceled", err)
		}
		return fail("malformed", err)
	}
	if err := a.storeExternalEPGDocument(ctx, feedKey, document); err != nil {
		return fail("database", err)
	}
	return nil
}

func (a *API) storeExternalEPGDocument(ctx context.Context, feedKey string, document externalEPGDocument) error {
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		return errSourceStore
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `INSERT INTO external_epg_feeds(feed_key,attempted_at,succeeded_at,error_code,channel_count,program_count,updated_at)
		VALUES($1,now(),now(),'',$2,$3,now())
		ON CONFLICT(feed_key) DO UPDATE SET attempted_at=now(),succeeded_at=now(),error_code='',
		channel_count=EXCLUDED.channel_count,program_count=EXCLUDED.program_count,updated_at=now()`, feedKey, document.ChannelCount, len(document.Programs)); err != nil {
		return errSourceStore
	}
	if _, err := tx.Exec(ctx, `DELETE FROM external_epg_programs WHERE feed_key=$1`, feedKey); err != nil {
		return errSourceStore
	}
	for start := 0; start < len(document.Programs); start += externalEPGBatchInsertChunk {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+externalEPGBatchInsertChunk, len(document.Programs))
		query, args := multiRowInsert("external_epg_programs",
			[]string{"feed_key", "channel_key", "starts_at", "ends_at", "title", "description"}, end-start, func(index int) []any {
				program := document.Programs[start+index]
				return []any{feedKey, program.ChannelKey, program.StartsAt, program.EndsAt, program.Title, program.Description}
			})
		if _, err := tx.Exec(ctx, query+" ON CONFLICT DO NOTHING", args...); err != nil {
			return errSourceStore
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return errSourceStore
	}
	return nil
}

func (a *API) runExternalEPG(ctx context.Context) {
	if a.cfg.DB == nil || len(a.cfg.EPGURLs) == 0 {
		return
	}
	a.pruneExternalEPGFeeds(ctx)
	a.syncStaleExternalEPGFeeds(ctx)
	ticker := time.NewTicker(externalEPGCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.syncStaleExternalEPGFeeds(ctx)
		}
	}
}

func (a *API) pruneExternalEPGFeeds(ctx context.Context) {
	keys := externalEPGFeedKeys(a.cfg.EPGURLs)
	if len(keys) == 0 {
		return
	}
	pruneCtx, cancel := context.WithTimeout(ctx, externalEPGStatusTimeout)
	defer cancel()
	_, _ = a.cfg.DB.Exec(pruneCtx, `DELETE FROM external_epg_feeds WHERE NOT (feed_key = ANY($1::text[]))`, keys)
}

func (a *API) externalEPGFeedNeedsSync(ctx context.Context, feedURL string) bool {
	var attempted time.Time
	var succeeded *time.Time
	var code string
	err := a.cfg.DB.QueryRow(ctx, `SELECT attempted_at,succeeded_at,error_code FROM external_epg_feeds WHERE feed_key=$1`, externalEPGFeedKey(feedURL)).Scan(&attempted, &succeeded, &code)
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	if err != nil {
		return false
	}
	now := time.Now()
	if succeeded != nil && now.Sub(*succeeded) < externalEPGRefreshInterval {
		return false
	}
	if code != "" && now.Sub(attempted) < externalEPGRetryInterval {
		return false
	}
	if succeeded == nil && code == "" && now.Sub(attempted) < externalEPGRetryInterval {
		return false
	}
	return true
}

func (a *API) syncStaleExternalEPGFeeds(ctx context.Context) {
	for _, feedURL := range a.cfg.EPGURLs {
		if ctx.Err() != nil {
			return
		}
		if !a.externalEPGFeedNeedsSync(ctx, feedURL) {
			continue
		}
		feedCtx, cancel := context.WithTimeout(ctx, externalEPGFetchTimeout+30*time.Second)
		_ = a.syncExternalEPGFeed(feedCtx, feedURL)
		cancel()
	}
}

func (a *API) externalEPGHasPrograms(ctx context.Context, tx pgx.Tx, feedKeys []string, now time.Time) (bool, error) {
	if len(feedKeys) == 0 {
		return false, nil
	}
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM external_epg_programs
		WHERE feed_key = ANY($1::text[]) AND ends_at > $2 AND starts_at < $3
	)`, feedKeys, now, now.Add(externalEPGGuideFutureWindow)).Scan(&exists)
	return exists, err
}

func (a *API) externalEPGReadyChannelKeys(ctx context.Context, tx pgx.Tx, feedKeys, keys []string, now time.Time) (map[string]struct{}, error) {
	ready := make(map[string]struct{}, len(keys))
	if len(feedKeys) == 0 || len(keys) == 0 {
		return ready, nil
	}
	rows, err := tx.Query(ctx, `SELECT k.channel_key
		FROM unnest($2::text[]) AS k(channel_key)
		WHERE EXISTS (
			SELECT 1 FROM external_epg_programs p
			WHERE p.feed_key = ANY($1::text[]) AND p.channel_key=k.channel_key
				AND p.ends_at > $3 AND p.starts_at < $4
		)`, feedKeys, keys, now, now.Add(externalEPGGuideFutureWindow))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		ready[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ready, nil
}

// externalEPGGuideChannelIDs returns the active live channels that can be
// served from the configured XMLTV feeds, so the TV guide can list channels
// that actually have programming without asking the provider for every row.
func (a *API) externalEPGGuideChannelIDs(ctx context.Context, tx pgx.Tx, sourceID string, generation int64, now time.Time) ([]string, bool, error) {
	feedKeys := externalEPGFeedKeys(a.cfg.EPGURLs)
	active, err := a.externalEPGHasPrograms(ctx, tx, feedKeys, now)
	if err != nil {
		return nil, true, err
	}
	if !active {
		return nil, false, nil
	}
	rows, err := tx.Query(ctx, `SELECT e.id,COALESCE(m.epg_channel_id,''),e.title
		FROM source_catalog_entries e
		LEFT JOIN source_live_epg_ids m ON m.source_id=e.source_id AND m.generation=e.generation AND m.channel_id=e.id
		WHERE e.source_id=$1 AND e.generation=$2 AND e.kind='live'
			AND (m.epg_channel_id IS NOT NULL OR e.title ~* $3)`,
		sourceID, generation, externalEPGTitlePrefixSQL)
	if err != nil {
		return nil, true, err
	}
	defer rows.Close()
	type candidate struct{ id, key string }
	candidates := make([]candidate, 0, 256)
	keySet := make(map[string]struct{}, 256)
	for rows.Next() {
		var id, epgID, title string
		if err := rows.Scan(&id, &epgID, &title); err != nil {
			return nil, true, err
		}
		key := externalEPGChannelKey(title, epgID)
		if key == "" {
			continue
		}
		candidates = append(candidates, candidate{id: id, key: key})
		keySet[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, true, err
	}
	readyKeys, err := a.externalEPGReadyChannelKeys(ctx, tx, feedKeys, sortedStringKeys(keySet), now)
	if err != nil {
		return nil, true, err
	}
	ids := make([]string, 0, len(candidates))
	for _, entry := range candidates {
		if _, ok := readyKeys[entry.key]; ok {
			ids = append(ids, entry.id)
		}
	}
	return ids, true, nil
}

func (a *API) externalChannelGuide(ctx context.Context, src *source, channelID string, generation int64, now time.Time) (liveGuide, bool) {
	feedKeys := externalEPGFeedKeys(a.cfg.EPGURLs)
	if a.cfg.DB == nil || len(feedKeys) == 0 {
		return liveGuide{}, false
	}
	var epgID, title string
	var activeGeneration int64
	err := a.cfg.DB.QueryRow(ctx, `SELECT s.active_generation,COALESCE(m.epg_channel_id,''),e.title
		FROM source_catalog_state s
		JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation AND e.kind='live' AND e.id=$3
		LEFT JOIN source_live_epg_ids m ON m.source_id=s.source_id AND m.generation=s.active_generation AND m.channel_id=e.id
		WHERE s.source_id=$1 AND s.active_generation=$2`, src.ID, generation, channelID).Scan(&activeGeneration, &epgID, &title)
	if err != nil || activeGeneration != generation {
		return liveGuide{}, false
	}
	channelKey := externalEPGChannelKey(title, epgID)
	if channelKey == "" {
		return liveGuide{}, false
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT title,starts_at,ends_at,description
		FROM external_epg_programs
		WHERE feed_key = ANY($1::text[]) AND channel_key=$2 AND ends_at > $3 AND starts_at < $4
		ORDER BY starts_at,ends_at
		LIMIT $5`, feedKeys, channelKey, now.Add(-externalEPGGuidePastWindow), now.Add(externalEPGGuideFutureWindow), externalEPGGuideRowLimit)
	if err != nil {
		return liveGuide{}, false
	}
	defer rows.Close()
	programs := make([]guideProgram, 0, 16)
	for rows.Next() {
		var title, description string
		var startsAt, endsAt time.Time
		if err := rows.Scan(&title, &startsAt, &endsAt, &description); err != nil {
			return liveGuide{}, false
		}
		programs = append(programs, guideProgram{Title: title, StartsAt: startsAt.UTC(), EndsAt: endsAt.UTC(), Description: description})
	}
	if rows.Err() != nil || len(programs) == 0 {
		return liveGuide{}, false
	}
	guide := resolveLiveGuide(programs, now)
	if guide.Status != "ready" {
		return liveGuide{}, false
	}
	return guide, true
}

func (a *API) externalGuidesBatch(ctx context.Context, src *source, targets []guideTarget, now time.Time) map[string]liveGuide {
	feedKeys := externalEPGFeedKeys(a.cfg.EPGURLs)
	if a.cfg.DB == nil || len(feedKeys) == 0 || len(targets) == 0 {
		return nil
	}
	targetByID := make(map[string]guideTarget, len(targets))
	ids := make([]string, 0, len(targets))
	for _, target := range targets {
		targetByID[target.id] = target
		ids = append(ids, target.id)
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT s.active_generation,e.id,COALESCE(m.epg_channel_id,''),e.title
		FROM source_catalog_state s
		JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation AND e.kind='live' AND e.id = ANY($2::text[])
		LEFT JOIN source_live_epg_ids m ON m.source_id=s.source_id AND m.generation=s.active_generation AND m.channel_id=e.id
		WHERE s.source_id=$1`, src.ID, ids)
	if err != nil {
		return nil
	}
	keyForChannel := make(map[string]string)
	keySet := make(map[string]struct{})
	for rows.Next() {
		var generation int64
		var channelID, epgID, title string
		if err := rows.Scan(&generation, &channelID, &epgID, &title); err != nil {
			rows.Close()
			return nil
		}
		target, ok := targetByID[channelID]
		if !ok || target.generation != generation {
			continue
		}
		key := externalEPGChannelKey(title, epgID)
		if key == "" {
			continue
		}
		keyForChannel[channelID] = key
		keySet[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil
	}
	rows.Close()
	if len(keySet) == 0 {
		return nil
	}
	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	programRows, err := a.cfg.DB.Query(ctx, `SELECT k.channel_key,p.title,p.starts_at,p.ends_at,p.description
		FROM unnest($2::text[]) AS k(channel_key)
		CROSS JOIN LATERAL (
			SELECT p.title,p.starts_at,p.ends_at,p.description
			FROM external_epg_programs p
			WHERE p.feed_key = ANY($1::text[]) AND p.channel_key=k.channel_key AND p.ends_at > $3 AND p.starts_at < $4
			ORDER BY p.starts_at,p.ends_at
			LIMIT $5
		) p
		ORDER BY k.channel_key,p.starts_at,p.ends_at`, feedKeys, keys, now.Add(-externalEPGGuidePastWindow), now.Add(externalEPGGuideFutureWindow), externalEPGGuideRowLimit)
	if err != nil {
		return nil
	}
	defer programRows.Close()
	programsByKey := make(map[string][]guideProgram, len(keys))
	for programRows.Next() {
		var channelKey, title, description string
		var startsAt, endsAt time.Time
		if err := programRows.Scan(&channelKey, &title, &startsAt, &endsAt, &description); err != nil {
			return nil
		}
		programsByKey[channelKey] = append(programsByKey[channelKey], guideProgram{Title: title, StartsAt: startsAt.UTC(), EndsAt: endsAt.UTC(), Description: description})
	}
	if programRows.Err() != nil {
		return nil
	}
	var activeGeneration int64
	if err := a.cfg.DB.QueryRow(ctx, `SELECT active_generation FROM source_catalog_state WHERE source_id=$1`, src.ID).Scan(&activeGeneration); err != nil {
		return nil
	}
	guides := make(map[string]liveGuide)
	for channelID, channelKey := range keyForChannel {
		target := targetByID[channelID]
		if target.generation != activeGeneration {
			continue
		}
		list := programsByKey[channelKey]
		if len(list) == 0 {
			continue
		}
		guide := resolveLiveGuide(list, now)
		if guide.Status == "ready" {
			guides[channelID] = guide
		}
	}
	if len(guides) == 0 {
		return nil
	}
	return guides
}
