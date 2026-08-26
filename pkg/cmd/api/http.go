package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var linkNextRE = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// FindNextPageURI parses the Link header and returns the next page URL if available.
func FindNextPageURI(resp *http.Response) (string, bool) {
	if resp == nil {
		return "", false
	}
	for _, link := range resp.Header.Values("Link") {
		for _, part := range strings.Split(link, ",") {
			matches := linkNextRE.FindStringSubmatch(strings.TrimSpace(part))
			if len(matches) > 1 {
				return matches[1], true
			}
		}
	}
	return "", false
}

// PaginationOptions controls the execution of paginated API requests.
type PaginationOptions struct {
	Client    *http.Client
	MaxPages  int
	PageCallback func(resp *http.Response) error
}

// ExecutePaginatedRequest executes an initial request and follows rel="next" links using the authenticated client.
func ExecutePaginatedRequest(ctx context.Context, initialReq *http.Request, opts PaginationOptions) error {
	if opts.Client == nil {
		opts.Client = http.DefaultClient
	}

	currentReq := initialReq.WithContext(ctx)
	pageCount := 0

	for {
		pageCount++
		resp, err := opts.Client.Do(currentReq)
		if err != nil {
			return fmt.Errorf("request failed on page %d: %w", pageCount, err)
		}

		if opts.PageCallback != nil {
			if err := opts.PageCallback(resp); err != nil {
				resp.Body.Close()
				return err
			}
		}
		resp.Body.Close()

		if opts.MaxPages > 0 && pageCount >= opts.MaxPages {
			break
		}

		nextURI, hasNext := FindNextPageURI(resp)
		if !hasNext || nextURI == "" {
			break
		}

		nextReq, err := http.NewRequestWithContext(ctx, "GET", nextURI, nil)
		if err != nil {
			return fmt.Errorf("failed to build next page request: %w", err)
		}

		// Copy original non-auth headers, letting the authenticated client RoundTripper manage dynamic tokens
		for k, vv := range initialReq.Header {
			if strings.EqualFold(k, "Authorization") {
				continue
			}
			for _, v := range vv {
				nextReq.Header.Add(k, v)
			}
		}

		currentReq = nextReq
	}

	return nil
}
