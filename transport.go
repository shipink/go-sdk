package shipink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// ─── Wire shapes ────────────────────────────────────────────────────────────

type meta struct {
	Status  int           `json:"status"`
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Total   *int          `json:"total"`
	Details []ErrorDetail `json:"details"`
}

// envelope keeps the data as it came, so an answer that says "failed" is
// seen before anything tries to read its data.
type envelope struct {
	Success *bool           `json:"success"`
	Meta    *meta           `json:"meta"`
	Data    json.RawMessage `json:"data"`
}

// errorBody covers every error shape the API and its gateway produce.
type errorBody struct {
	Meta             *meta  `json:"meta"`
	Message          string `json:"message"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type tokenBody struct {
	AccessToken      string     `json:"access_token"`
	RefreshToken     string     `json:"refresh_token"`
	ExpiresIn        int        `json:"expires_in"`
	Error            string     `json:"error"`
	ErrorDescription string     `json:"error_description"`
	Meta             *meta      `json:"meta"`
	Data             *tokenBody `json:"data"`
}

// ─── Token ──────────────────────────────────────────────────────────────────

// tokenSource logs in once, keeps the token, and renews it shortly before it
// expires. Callers that arrive during a renewal wait for it instead of
// starting their own.
type tokenSource struct {
	c *Client

	mu      sync.RWMutex
	access  string
	refresh string
	expires time.Time

	gate chan struct{} // a mutex whose wait can be cancelled
}

func (t *tokenSource) current() (string, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.access, t.access != "" && t.c.now().Before(t.expires)
}

func (t *tokenSource) get(ctx context.Context) (string, error) {
	if token, ok := t.current(); ok {
		return token, nil
	}

	select {
	case t.gate <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-t.gate }()

	if token, ok := t.current(); ok {
		return token, nil
	}
	if t.c.username == "" || t.c.password == "" {
		return "", errors.New("shipink: username and password are required")
	}

	t.mu.RLock()
	refresh := t.refresh
	t.mu.RUnlock()

	var body *tokenBody
	if refresh != "" {
		var err error
		if body, err = t.request(ctx, map[string]string{"refresh_token": refresh}); err != nil {
			var apiErr *Error
			if !errors.As(err, &apiErr) || !rejected(apiErr.StatusCode) {
				return "", err // network, timeout, cancellation, or the login service is down
			}
			body = nil // the refresh token expired too: full login
			t.mu.Lock()
			if t.refresh == refresh {
				t.refresh = "" // do not offer it again
			}
			t.mu.Unlock()
		}
	}
	if body == nil {
		var err error
		if body, err = t.request(ctx, map[string]string{"username": t.c.username, "password": t.c.password}); err != nil {
			var apiErr *Error
			if errors.As(err, &apiErr) && rejected(apiErr.StatusCode) {
				return "", &AuthError{Err: apiErr}
			}
			return "", err // a 5xx from the login service says nothing about the password
		}
	}

	lifetime := body.ExpiresIn
	if lifetime <= 0 {
		lifetime = 300
	}
	margin := min(60, lifetime/2)

	t.mu.Lock()
	t.access = body.AccessToken
	t.refresh = body.RefreshToken
	t.expires = t.c.now().Add(time.Duration(lifetime-margin) * time.Second)
	t.mu.Unlock()
	return body.AccessToken, nil
}

// rejected reports whether /token turned the credentials down, as opposed to
// failing for a reason of its own (5xx, 429).
func rejected(status int) bool {
	return status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden
}

// invalidate is called when the API rejected token: the next call gets a new one.
func (t *tokenSource) invalidate(token string) {
	t.mu.Lock()
	if t.access == token {
		t.access = ""
	}
	t.mu.Unlock()
}

func (t *tokenSource) request(ctx context.Context, payload map[string]string) (*tokenBody, error) {
	body, _ := json.Marshal(payload)
	status, raw, err := t.c.roundTrip(ctx, http.MethodPost, "/token", "", body, t.c.timeout, "")
	if err != nil {
		return nil, err
	}

	var parsed tokenBody
	_ = json.Unmarshal(raw, &parsed) // gateway error pages are not JSON
	token := &parsed
	if parsed.Data != nil {
		token = parsed.Data
	}
	if status >= 200 && status < 300 && token.AccessToken != "" {
		return token, nil
	}

	// /token speaks OAuth: {"error": "invalid_grant", "error_description": "..."}.
	e := &Error{StatusCode: status, Code: parsed.Error, Message: parsed.ErrorDescription, Body: snippet(raw)}
	if parsed.Meta != nil {
		e.Code = firstNonEmpty(e.Code, parsed.Meta.Code)
		e.Message = firstNonEmpty(e.Message, parsed.Meta.Message)
	}
	if e.Message == "" {
		e.Message = fmt.Sprintf("login failed with HTTP %d", status)
	}
	return nil, e
}

// ─── Requests ───────────────────────────────────────────────────────────────

type requestOptions struct {
	timeout  time.Duration
	language string
}

// send runs one API call: token, time limit, retries, and turning the answer
// into data or an error. A nil result with a nil error means the API answered
// without data.
func send[T any](ctx context.Context, c *Client, method, path string, body any, o requestOptions) (*T, *int, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, nil, fmt.Errorf("shipink: encoding request: %w", err)
		}
	}
	if o.timeout <= 0 {
		o.timeout = c.timeout
	}

	isRead := method == http.MethodGet
	reauthenticated := false

	for attempt := 0; ; attempt++ {
		token, err := c.tokens.get(ctx)
		if err != nil {
			return nil, nil, err
		}

		status, raw, err := c.roundTrip(ctx, method, path, token, payload, o.timeout, o.language)
		if err != nil {
			// A read that failed on the network is always safe to repeat. A
			// timeout or a cancellation is not repeated.
			var timeout *TimeoutError
			if isRead && attempt < c.maxRetries && ctx.Err() == nil && !errors.As(err, &timeout) {
				if err := c.sleep(ctx, backoff(attempt)); err != nil {
					return nil, nil, err
				}
				continue
			}
			return nil, nil, err
		}

		if status == http.StatusUnauthorized && !reauthenticated {
			// The token was rejected before its time: get a new one and try once more.
			reauthenticated = true
			c.tokens.invalidate(token)
			attempt--
			continue
		}

		if status >= 200 && status < 300 {
			data, total, ok, err := decode[T](raw, status)
			if err != nil || ok {
				return data, total, err
			}
		}

		apiErr := readError(status, raw)
		gateway := status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
		if attempt < c.maxRetries && (apiErr.Retryable() || (isRead && gateway)) {
			if err := c.sleep(ctx, backoff(attempt)); err != nil {
				return nil, nil, err
			}
			continue
		}
		return nil, nil, apiErr
	}
}

func backoff(attempt int) time.Duration { return time.Second << attempt }

// roundTrip sends one HTTP request and returns the status and the whole body.
func (c *Client) roundTrip(ctx context.Context, method, path, token string, payload []byte, timeout time.Duration, language string) (int, []byte, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(limited, method, c.baseURL+path, body)
	if err != nil {
		return 0, nil, fmt.Errorf("shipink: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "shipink-go/"+Version)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if language != "" {
		req.Header.Set("X-Language", language)
	}

	res, err := c.http.Do(req)
	var raw []byte
	if err == nil {
		raw, err = io.ReadAll(res.Body)
		res.Body.Close()
	}
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err() // the caller's own cancellation or deadline
		}
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			return 0, nil, &TimeoutError{Method: method, Path: path, Timeout: timeout}
		}
		return 0, nil, fmt.Errorf("shipink: %s %s: %w", method, path, err)
	}
	return res.StatusCode, raw, nil
}

// decode reads a successful answer. Answers are wrapped as {success, meta,
// data}; the docs show some of them unwrapped, so a body that is not a
// wrapper is read as the data itself. ok is false when the wrapper says the
// call failed.
func decode[T any](raw []byte, status int) (data *T, total *int, ok bool, err error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil, true, nil
	}

	unreadable := func(err error) *Error {
		return &Error{StatusCode: status, Message: "the answer could not be read: " + err.Error(), Body: snippet(raw)}
	}

	body := raw
	var env envelope
	if json.Unmarshal(raw, &env) == nil && (env.Success != nil || env.Meta != nil || env.Data != nil) {
		if env.Success != nil && !*env.Success {
			return nil, nil, false, nil
		}
		if env.Meta != nil {
			total = env.Meta.Total
		}
		if len(env.Data) == 0 || string(env.Data) == "null" {
			return nil, total, true, nil
		}
		body = env.Data
	}

	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, nil, false, unreadable(err)
	}
	return &value, total, true, nil
}

func readError(status int, raw []byte) *Error {
	var body errorBody
	_ = json.Unmarshal(raw, &body) // gateway errors (401, 502) can be empty or not JSON

	e := &Error{StatusCode: status, Code: body.Error, Body: snippet(raw)}
	e.Message = firstNonEmpty(body.Message, body.ErrorDescription)
	if body.Meta != nil {
		e.Code = firstNonEmpty(body.Meta.Code, e.Code)
		e.Message = firstNonEmpty(body.Meta.Message, e.Message)
		e.Details = body.Meta.Details
	}
	if e.Message == "" {
		e.Message = "request failed"
	}
	return e
}

// ─── What the services call ─────────────────────────────────────────────────

// one is for calls that must return an object.
func one[T any](ctx context.Context, c *Client, method, path string, body any, o requestOptions) (*T, error) {
	data, _, err := send[T](ctx, c, method, path, body, o)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, &Error{StatusCode: http.StatusOK, Message: "the API answered " + path + " without data"}
	}
	return data, nil
}

func list[T any](ctx context.Context, c *Client, method, path string, body any) ([]T, error) {
	data, _, err := send[[]T](ctx, c, method, path, body, requestOptions{})
	if err != nil || data == nil {
		return nil, err
	}
	return *data, nil
}

func remove(ctx context.Context, c *Client, path string) error {
	_, _, err := send[json.RawMessage](ctx, c, http.MethodDelete, path, nil, requestOptions{})
	return err
}

func page[T any](ctx context.Context, c *Client, path string, opts ListOptions, filter url.Values) (*Page[T], error) {
	if opts.Page == 0 {
		opts.Page = 1
	}
	if opts.Limit == 0 {
		opts.Limit = 10
	}
	if opts.Page < 1 {
		return nil, errors.New("shipink: pages start at 1")
	}
	if opts.Limit < 1 || opts.Limit > 100 {
		return nil, errors.New("shipink: limit must be between 1 and 100")
	}

	query := "?page=" + strconv.Itoa(opts.Page) + "&limit=" + strconv.Itoa(opts.Limit)
	if len(filter) > 0 {
		query += "&" + filter.Encode()
	}
	data, total, err := send[[]T](ctx, c, http.MethodGet, path+query, nil, requestOptions{})
	if err != nil {
		return nil, err
	}

	p := &Page[T]{Page: opts.Page, Limit: opts.Limit}
	if data != nil {
		p.Items = *data
	}
	if total != nil {
		p.Total, p.hasTotal = *total, true
	}
	return p, nil
}

// all walks every page. It stops at the first error, which it yields with a zero item.
func all[T any](ctx context.Context, c *Client, path string, filter url.Values) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for n := 1; ; n++ {
			p, err := page[T](ctx, c, path, ListOptions{Page: n, Limit: 100}, filter)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range p.Items {
				if !yield(item, nil) {
					return
				}
			}
			if !p.HasMore() {
				return
			}
		}
	}
}

func id(path, value string) string { return path + "/" + url.PathEscape(value) }

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func snippet(raw []byte) string {
	if len(raw) > 2048 {
		raw = raw[:2048]
	}
	return string(raw)
}
