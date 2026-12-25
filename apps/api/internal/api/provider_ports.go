package api

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// ParseProviderPorts validates the optional extra TCP ports that may be used
// for Xtream control and provider media connections. Empty input preserves the
// default port policy.
func ParseProviderPorts(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	seen := make(map[string]struct{})
	ports := make([]string, 0, 4)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		number, err := strconv.Atoi(entry)
		if err != nil || number < 1024 || number > 65535 || strconv.Itoa(number) != entry {
			return nil, errors.New("invalid provider port")
		}
		if _, exists := seen[entry]; exists {
			continue
		}
		seen[entry] = struct{}{}
		ports = append(ports, entry)
	}
	return ports, nil
}

func portAllowedIn(port string, extra []string) bool {
	if port == "" {
		return false
	}
	for _, candidate := range extra {
		if candidate == port {
			return true
		}
	}
	return false
}

func providerControlPortAllowed(scheme, port string, extra []string) bool {
	if scheme != "http" && scheme != "https" {
		return false
	}
	if port == "" {
		return true
	}
	if scheme == "http" && port == "80" || scheme == "https" && port == "443" {
		return true
	}
	return portAllowedIn(port, extra)
}

func providerPortAllowedWithExtras(u *url.URL, extra []string) bool {
	if u == nil {
		return false
	}
	port := u.Port()
	if port == "" {
		return true
	}
	if u.Scheme == "http" && (port == "80" || port == "8000" || port == "8080" || port == "8081" || port == "8880" || port == "8888") || u.Scheme == "https" && (port == "443" || port == "8443") {
		return true
	}
	return portAllowedIn(port, extra)
}

func mediaDialPortAllowedWithExtras(port string, extra []string) bool {
	if port == "80" || port == "443" || port == "8000" || port == "8080" || port == "8081" || port == "8443" || port == "8880" || port == "8888" {
		return true
	}
	return portAllowedIn(port, extra)
}

func validMediaURLWithPorts(u *url.URL, extra []string) bool {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawFragment != "" || strings.Contains(u.Hostname(), "%") {
		return false
	}
	return providerPortAllowedWithExtras(u, extra)
}

func validImageURLWithPorts(u *url.URL, extra []string) bool {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawFragment != "" || strings.Contains(u.Hostname(), "%") {
		return false
	}
	port := u.Port()
	return port == "" || port == "80" || port == "443" || portAllowedIn(port, extra)
}
