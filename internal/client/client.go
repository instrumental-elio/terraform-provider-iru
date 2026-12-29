// Package client is a typed HTTP client for the Iru (Kandji) Endpoint Management
// REST API. It handles bearer auth, retry/backoff on transient errors, and typed
// error mapping so resources can detect 404s and refresh cleanly.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTimeout  = 60 * time.Second
	maxRetries      = 4
	userAgentPrefix = "terraform-provider-iru"
)

// errDecode is a success status with a body that is not the expected JSON.
var errDecode = errors.New("decoding response")

// baseRetryDelay is the exponential-backoff base. It is a var (not const) so tests
// can shrink it; production keeps the 2s default per the API retry guidance.
var baseRetryDelay = 2 * time.Second

// Client talks to a single Iru tenant.
type Client struct {
	baseURL    string
	token      string
	userAgent  string
	httpClient *http.Client
	// uploadClient has no overall timeout: large uploads are bounded by ctx instead.
	uploadClient *http.Client
}

// New builds a Client. baseURL is the full tenant API URL
// (e.g. https://acme.api.kandji.io); it is trimmed of a trailing slash.
func New(baseURL, token, version string) *Client {
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		token:     token,
		userAgent: userAgentPrefix + "/" + version,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		uploadClient: &http.Client{},
	}
}

// SetHTTPClient swaps the underlying http.Client (used by tests to point at an
// httptest server).
func (c *Client) SetHTTPClient(h *http.Client) { c.httpClient = h }

// DoJSON performs a request with a JSON body (or nil) and decodes a JSON response
// into out (or nil to ignore the body). It retries transient failures.
func (c *Client) DoJSON(ctx context.Context, method, path string, body, out interface{}) error {
	_, err := c.doJSON(ctx, method, path, body, out)
	return err
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) (*response, error) {
	reqBody, err := encodeJSON(body)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, method, path, "application/json", reqBody, out)
}

func encodeJSON(body any) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encoding request body: %w", err)
	}
	return encoded, nil
}

// doJSONOnce is DoJSON without retries, for a write that must not be replayed over
// a change made in between.
func (c *Client) doJSONOnce(ctx context.Context, method, path string, body, out any) error {
	reqBody, err := encodeJSON(body)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, method, path, "application/json", reqBody)
	if err != nil {
		return err
	}
	resp, err := c.roundTrip(req)
	if err != nil {
		return err
	}
	return resp.decode(out)
}

// DoRaw performs a request with a caller-provided content type and raw body bytes.
// Used for urlencoded (custom-apps, blueprints) and multipart (profiles) requests.
func (c *Client) DoRaw(ctx context.Context, method, path, contentType string, body []byte, out interface{}) error {
	_, err := c.do(ctx, method, path, contentType, body, out)
	return err
}

// replayable reports whether a request can be sent again after a failure that may
// have happened once the server had already applied it. A repeated POST can create a
// duplicate object. (A 429 is refused before processing, so any method can retry it.)
func replayable(method string) bool { return method != http.MethodPost }

func unknownOutcome(err error) error {
	return fmt.Errorf("request failed and was not retried, because Iru may have already applied it; "+
		"check the tenant before applying again: %w", err)
}

// do sends a request, retrying transient failures, decodes the response into out
// and returns the response.
func (c *Client) do(ctx context.Context, method, path, contentType string, body []byte, out any) (*response, error) {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := time.Duration(math.Pow(2, float64(attempt-1))) * baseRetryDelay
			if err := wait(ctx, delay); err != nil {
				return nil, err
			}
		}
		req, err := c.newRequest(ctx, method, path, contentType, body)
		if err != nil {
			return nil, err
		}
		resp, retry, err := c.attempt(req)
		if retry {
			lastErr = err
			continue
		}
		if err != nil {
			return nil, err
		}
		return resp, resp.decode(out)
	}
	return nil, fmt.Errorf("request failed after %d retries: %w", maxRetries, lastErr)
}

func (c *Client) newRequest(ctx context.Context, method, path, contentType string, body []byte) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if contentType != "" && body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	return req, nil
}

// attempt sends one request. retry reports that the failure in err is transient and
// the request may be sent again; a Retry-After delay has then already been waited.
func (c *Client) attempt(req *http.Request) (resp *response, retry bool, err error) {
	resp, err = c.roundTrip(req)
	if err != nil {
		if !replayable(req.Method) {
			return nil, false, unknownOutcome(err)
		}
		return nil, true, err // network error or truncated response
	}
	throttled := resp.status == http.StatusTooManyRequests
	if !throttled && resp.status < 500 {
		return resp, false, nil
	}
	apiErr := &APIError{StatusCode: resp.status, Body: string(resp.body)}
	if !throttled && !replayable(req.Method) {
		return nil, false, unknownOutcome(apiErr)
	}
	if secs, perr := strconv.Atoi(resp.header.Get("Retry-After")); perr == nil {
		if err := wait(req.Context(), time.Duration(secs)*time.Second); err != nil {
			return nil, false, err
		}
	}
	return nil, true, apiErr
}

func (c *Client) roundTrip(req *http.Request) (*response, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &TransportError{err}
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, &TransportError{fmt.Errorf("reading response (status %d): %w", resp.StatusCode, err)}
	}
	return &response{status: resp.StatusCode, header: resp.Header, body: body}, nil
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

// decode maps error statuses to typed errors and unmarshals a success body into out.
func (r *response) decode(out any) error {
	if r.status == http.StatusNotFound {
		return &NotFoundError{Body: string(r.body)}
	}
	if r.status >= 400 {
		return &APIError{StatusCode: r.status, Body: string(r.body)}
	}
	if out != nil && r.status != http.StatusNoContent && len(r.body) > 0 {
		if err := json.Unmarshal(r.body, out); err != nil {
			return fmt.Errorf("%w: %w", errDecode, err)
		}
	}
	return nil
}
