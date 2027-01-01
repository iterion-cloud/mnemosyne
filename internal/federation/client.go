package federation

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/strictjson"
)

const (
	KnowledgePathV2 = "/v2/knowledge"
	OriginHeader    = "Mnemosyne-Origin"
	AdmissionHeader = "Mnemosyne-Admission"
)

// PeerHTTPClient restricts TLS to the selected hybrid group. The caller
// supplies an HTTPS URL with a validated host and a deadline for each call.
func PeerHTTPClient(exchange string) (*http.Client, bool) {
	group := p384Hybrid
	switch exchange {
	case "", "p384":
		if group == 0 {
			return nil, false
		}
	case "x25519":
		group = tls.X25519MLKEM768
	default:
		return nil, false
	}
	// In particular, do not inherit HTTP_PROXY or follow a redirect with
	// a private request body, even to a different path on the same origin.
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:       tls.VersionTLS13,
				CurvePreferences: []tls.CurveID{group},
			},
			DisableCompression:     true,
			MaxResponseHeaderBytes: 32 << 10,
			IdleConnTimeout:        30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, true
}

const responseLimit = 1 << 20

func echoes(h http.Header, name, want string) bool {
	values := h.Values(name)
	return len(values) == 1 && values[0] == want
}

// Keep every error local and independent of the remote body. Even a 403 can
// include the names of all other spaces to which the reader has access.
func (c *Client) post(ctx context.Context, t Target, input, output any) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	o := c.origins[t.Origin]
	body, err := json.Marshal(input)
	if err != nil {
		return "invalid_request"
	}
	path := "/v1/knowledge"
	if o.admission != "" {
		path = KnowledgePathV2
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+o.host+path, bytes.NewReader(body))
	if err != nil {
		return "invalid_request"
	}
	req.Header.Set("Authorization", "Bearer "+o.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	if o.admission != "" {
		req.Header.Set(OriginHeader, t.Origin)
		req.Header.Set(AdmissionHeader, o.admission)
	}
	res, err := o.http.Do(req)
	if err != nil {
		return failure(ctx, err)
	}
	defer res.Body.Close()
	if o.admission != "" && (res.StatusCode == http.StatusOK || res.StatusCode == http.StatusNotFound) {
		if !echoes(res.Header, OriginHeader, t.Origin) || !echoes(res.Header, AdmissionHeader, o.admission) {
			return "invalid_response"
		}
	}
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return "denied"
	case http.StatusNotFound:
		return "missing"
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return "timeout"
	default:
		if res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests {
			return "unavailable"
		}
		return "invalid_response"
	}
	media, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || res.ContentLength > responseLimit {
		return "invalid_response"
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
	if err != nil {
		return failure(ctx, err)
	}
	if len(data) > responseLimit || !strictjson.Decode(data, output) {
		return "invalid_response"
	}
	return "ok"
}

func failure(ctx context.Context, err error) string {
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "unavailable"
}

type LookupRequest struct {
	Profile   string `json:"profile"`
	Target    Target `json:"target"`
	Reference string `json:"reference"`
}

type LookupResult struct {
	Status  string    `json:"status"`
	Current *Snapshot `json:"current,omitempty"`
}

type Snapshot struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Archived string `json:"archived,omitempty"`
}

type currentNote struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Archived *string `json:"archived"`
	Author   *string `json:"author"`
	At       *string `json:"at"`
}

type readResponse struct {
	Current *currentNote `json:"current"`
}

type readResponseV2 struct {
	Space   string       `json:"space"`
	Page    string       `json:"page"`
	Block   string       `json:"block"`
	Current *currentNote `json:"current"`
}

// The two actions share the optional author and timestamp of the last write.
func validMetadata(author, at *string) bool {
	if author != nil && !citation.ValidName(*author) {
		return false
	}
	if at == nil {
		return true
	}
	_, err := time.Parse(time.RFC3339Nano, *at)
	return err == nil
}

// Lookup compares the reported revision at the separately selected target.
// Only F2 reports the address. Equality is not proof of origin.
func (c *Client) Lookup(ctx context.Context, req LookupRequest, includeText bool) LookupResult {
	t := req.Target
	ref, ok := citation.Parse(req.Reference)
	if !ok || !validTarget(req.Profile, t) || t.Page != "" {
		return LookupResult{Status: "invalid_request"}
	}
	if !c.allows(req.Profile, t) || t.Origin != ref.Origin || t.Space != ref.Space {
		return LookupResult{Status: "unknown_target"}
	}
	input := map[string]string{"action": "read", "space": t.Space, "page": ref.Page, "block": ref.Block}
	var s *currentNote
	if t.Admission != "" {
		var response readResponseV2
		if status := c.post(ctx, t, input, &response); status != "ok" {
			return LookupResult{Status: status}
		}
		if response.Space != ref.Space || response.Page != ref.Page || response.Block != ref.Block {
			return LookupResult{Status: "invalid_response"}
		}
		s = response.Current
	} else {
		var response readResponse
		if status := c.post(ctx, t, input, &response); status != "ok" {
			return LookupResult{Status: status}
		}
		s = response.Current
	}
	if s == nil || !citation.ValidRevision(s.ID) || s.Text == "" || !validMetadata(s.Author, s.At) ||
		(s.Archived != nil && (*s.Archived == "" || len(*s.Archived) > 1000)) {
		return LookupResult{Status: "invalid_response"}
	}
	out := LookupResult{Status: "same_id"}
	current := Snapshot{ID: s.ID, Text: s.Text}
	if s.Archived != nil {
		out.Status = "archived"
		current.Archived = *s.Archived
	} else if s.ID != ref.Revision {
		out.Status = "different_id"
	}
	if includeText {
		out.Current = &current
	}
	return out
}
