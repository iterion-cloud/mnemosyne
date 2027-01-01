// Package federation reads explicitly selected Mnemosyne spaces. It never writes
// notes, discovers peers or shares credentials between origins.
package federation

import (
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/strictjson"
)

type Target struct {
	Origin    string `json:"origin"`
	Host      string `json:"host"`
	Space     string `json:"space"`
	Page      string `json:"page,omitempty"`
	Admission string `json:"admission,omitempty"`
}

type config struct {
	Profile string `json:"profile"`
	Origins []struct {
		Origin    string   `json:"origin"`
		Host      string   `json:"host"`
		Spaces    []string `json:"spaces"`
		TokenFile string   `json:"token_file"`
		Exchange  string   `json:"exchange,omitempty"`
		Admission *string  `json:"admission,omitempty"`
	} `json:"origins"`
}

type Client struct {
	profile string
	origins map[string]*origin
}

type origin struct {
	host      string
	spaces    map[string]bool
	admission string
	token     string
	http      *http.Client
}

// PrivateFile reads a bounded configuration or access file under a trusted
// directory. Check both the directory entry and open descriptor before reading.
func PrivateFile(path string, limit int64) ([]byte, bool) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, false
	}
	before, err := os.Lstat(path)
	if err != nil || !private(before) {
		return nil, false
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || !private(info) {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	return b, err == nil && int64(len(b)) <= limit
}

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidHost accepts one literal authority. No scheme, userinfo, path, zone,
// default port alias or URL escaping. Brackets are mandatory for IPv6.
func ValidHost(host string) bool {
	name := host
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		name = host[1 : len(host)-1]
	} else if strings.Contains(host, ":") {
		h, p, err := net.SplitHostPort(host)
		port, e := strconv.ParseUint(p, 10, 16)
		if err != nil || e != nil || port == 0 || port == 443 || strconv.FormatUint(port, 10) != p || net.JoinHostPort(h, p) != host {
			return false
		}
		name = h
	}
	if ip, err := netip.ParseAddr(name); err == nil {
		return ip.Zone() == "" && !ip.Is4In6() && ip.String() == name && ip.Is6() == strings.HasPrefix(host, "[")
	}
	if len(name) > 253 || strings.HasPrefix(host, "[") {
		return false
	}
	parts := strings.Split(name, ".")
	for _, part := range parts {
		if !label.MatchString(part) {
			return false
		}
	}
	// Exclude numeric addresses with ambiguous interpretations.
	last := parts[len(parts)-1]
	return last[0] >= 'a' && last[0] <= 'z'
}

func validTarget(profile string, t Target) bool {
	return citation.ValidName(profile) && citation.ValidOrigin(t.Origin) && ValidHost(t.Host) &&
		(t.Admission == "" || validAdmission(t.Origin, t.Admission)) &&
		citation.ValidName(t.Space) && (t.Page == "" || citation.ValidPage(t.Page))
}

func validAdmission(origin, admission string) bool {
	return admission != origin && citation.ValidOrigin(admission)
}

func (c *Client) allows(profile string, t Target) bool {
	o := c.origins[t.Origin]
	return c.profile == profile && o != nil && t.Host == o.host && o.spaces[t.Space] && t.Admission == o.admission
}

// Open validates the complete profile before any network call. The launcher
// chooses the profile by absolute path, independently of any received message.
func Open(path string) (*Client, bool) {
	b, ok := PrivateFile(path, 64<<10)
	var cfg config
	if !ok || !strictjson.Decode(b, &cfg) || !citation.ValidName(cfg.Profile) || len(cfg.Origins) == 0 {
		return nil, false
	}
	c := &Client{profile: cfg.Profile, origins: make(map[string]*origin)}
	ids := make(map[string]bool) // Incarnations and admissions must all be distinct.
	hosts, tokens := make(map[string]bool), make(map[string]bool)
	for _, entry := range cfg.Origins {
		if !citation.ValidOrigin(entry.Origin) || ids[entry.Origin] || !ValidHost(entry.Host) || hosts[entry.Host] || len(entry.Spaces) == 0 {
			return nil, false
		}
		var admission string
		if entry.Admission != nil {
			admission = *entry.Admission
			if len(entry.Spaces) != 1 || ids[admission] || !validAdmission(entry.Origin, admission) {
				return nil, false
			}
			ids[admission] = true
		}
		ids[entry.Origin] = true
		spaces := make(map[string]bool)
		for _, space := range entry.Spaces {
			if !citation.ValidName(space) || spaces[space] {
				return nil, false
			}
			spaces[space] = true
		}
		client, ok := PeerHTTPClient(entry.Exchange)
		if !ok {
			return nil, false
		}
		data, ok := PrivateFile(entry.TokenFile, 4096)
		token := strings.TrimSuffix(string(data), "\n")
		if !ok || !bearer.MatchString(token) || tokens[token] {
			return nil, false
		}
		hosts[entry.Host], tokens[token] = true, true
		c.origins[entry.Origin] = &origin{host: entry.Host, spaces: spaces, admission: admission, token: token, http: client}
	}
	return c, true
}

var bearer = regexp.MustCompile(`^[a-zA-Z0-9._~+/-]+=*$`)

func (c *Client) Close() {
	for _, o := range c.origins {
		o.http.CloseIdleConnections()
	}
}
