package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	apiClient "raraelachambr/cli/api"
)

type ApiOptions struct {
	HTTPClient *http.Client
	Paginate   bool
	MaxPages   int
	Method     string
	Endpoint   string
	Headers    map[string]string
	Body       io.Reader
	Writer     io.Writer
}

// RunApi executes the API command request with optional pagination and dynamic auth support.
func RunApi(ctx context.Context, opts *ApiOptions) error {
	if opts.Method == "" {
		opts.Method = "GET"
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = http.DefaultClient
	}

	req, err := http.NewRequestWithContext(ctx, opts.Method, opts.Endpoint, opts.Body)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	for k, v := range opts.Headers {
		req.Header.Set(k, v)
	}

	if !opts.Paginate {
		resp, err := opts.HTTPClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if opts.Writer != nil {
			_, err = io.Copy(opts.Writer, resp.Body)
			return err
		}
		return nil
	}

	return ExecutePaginatedRequest(ctx, req, PaginationOptions{
		Client:   opts.HTTPClient,
		MaxPages: opts.MaxPages,
		PageCallback: func(resp *http.Response) error {
			if opts.Writer != nil {
				_, err := io.Copy(opts.Writer, resp.Body)
				return err
			}
			return nil
		},
	})
}
