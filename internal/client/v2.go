package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Shared requests for API v2, which wraps objects and lists in {"data": ...} and
// paginates with a cursor in the Link header.

const v2PageSize = "500"

var (
	linkPattern = regexp.MustCompile(`<([^>]*)>([^<]*)`)
	// relPattern matches a rel parameter, quoted or not.
	relPattern = regexp.MustCompile(`(?i);\s*rel\s*=\s*(?:"([^"]*)"|([^\s;,"]+))`)
)

var (
	errNoData = errors.New("response has no data")
	errNoID   = errors.New("response has no id")
)

type dataEnvelope[T any] struct {
	Data *T `json:"data"`
}

func getV2[T any](ctx context.Context, c *Client, path string) (*T, error) {
	return requestV2[T](ctx, c.DoJSON, http.MethodGet, path, nil)
}

// patchOnceV2 sends the change a single time, whatever the failure.
func patchOnceV2[T any](ctx context.Context, c *Client, path string, body any) (*T, error) {
	return requestV2[T](ctx, c.doJSONOnce, http.MethodPatch, path, body)
}

// sender is DoJSON or doJSONOnce.
type sender func(ctx context.Context, method, path string, body, out any) error

func requestV2[T any](ctx context.Context, send sender, method, path string, body any) (*T, error) {
	var env dataEnvelope[T]
	if err := send(ctx, method, path, body, &env); err != nil {
		return nil, err
	}
	if env.Data == nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, errNoData)
	}
	return env.Data, nil
}

// createV2 creates an object, called what in errors. The returned object always has an ID.
func createV2[T any](ctx context.Context, c *Client, path, what string, body any, id func(*T) string) (*T, error) {
	object, err := requestV2[T](ctx, c.DoJSON, http.MethodPost, path, body)
	if err == nil && id(object) == "" {
		err = errNoID
	}
	if isUnusableAnswer(err) {
		return nil, fmt.Errorf("the %s may exist, so check Iru before applying again: %w", what, err)
	}
	return object, err
}

// isUnusableAnswer reports whether Iru accepted the request but its answer misses what
// was asked for.
func isUnusableAnswer(err error) bool {
	return errors.Is(err, errDecode) || errors.Is(err, errNoData) || errors.Is(err, errNoID)
}

// listV2 returns the items of every page. path must not carry a query string.
func listV2[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	q := url.Values{}
	for key, values := range query {
		q[key] = values
	}
	q.Set("limit", v2PageSize)

	var all []T
	seen := map[string]bool{}
	for {
		items, cursor, err := pageV2[T](ctx, c, path+"?"+q.Encode())
		if err != nil {
			return nil, fmt.Errorf("listing %s: %w", path, err)
		}
		all = append(all, items...)
		if cursor == "" {
			return all, nil
		}
		if seen[cursor] {
			return nil, fmt.Errorf("listing %s: the API repeated a page cursor", path)
		}
		seen[cursor] = true
		q.Set("cursor", cursor)
	}
}

// pageV2 fetches one page and returns its items and the next cursor.
func pageV2[T any](ctx context.Context, c *Client, pathAndQuery string) ([]T, string, error) {
	var env dataEnvelope[[]T]
	resp, err := c.do(ctx, http.MethodGet, pathAndQuery, "", nil, &env)
	if err != nil {
		return nil, "", err
	}
	if env.Data == nil {
		return nil, "", errNoData
	}
	cursor, err := nextCursor(resp.header)
	return *env.Data, cursor, err
}

// nextCursor returns the cursor of the rel="next" link, or "" on the last page.
// Only the cursor is taken from the URL, so the token never goes to another host.
func nextCursor(header http.Header) (string, error) {
	links := strings.Join(header.Values("Link"), ",")
	for _, match := range linkPattern.FindAllStringSubmatch(links, -1) {
		if !isNext(match[2]) {
			continue
		}
		next, err := url.Parse(match[1])
		if err != nil {
			return "", fmt.Errorf("parsing next page link: %w", err)
		}
		cursor := next.Query().Get("cursor")
		if cursor == "" {
			return "", errors.New("next page link has no cursor")
		}
		return cursor, nil
	}
	return "", nil
}

// isNext reports whether the parameters of a link give it the relation "next".
func isNext(parameters string) bool {
	rel := relPattern.FindStringSubmatch(parameters)
	return rel != nil && slices.Contains(strings.Fields(strings.ToLower(rel[1]+rel[2])), "next")
}

// dryRunV2 asks the API to validate a change without applying it.
func (c *Client) dryRunV2(ctx context.Context, method, path string, body any) error {
	separator := "?"
	if containsQuery(path) {
		separator = "&"
	}
	resp, err := c.doJSON(ctx, method, path+separator+"dry_run=true", body, nil)
	if err != nil {
		return err
	}
	if resp.status != http.StatusNoContent {
		return fmt.Errorf("%s %s: the dry run answered %d instead of 204, so the API may have saved the change",
			method, path, resp.status)
	}
	return nil
}
