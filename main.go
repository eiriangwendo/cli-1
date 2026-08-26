package main

import (
	"context"
	"fmt"
	"os"

	"raraelachambr/cli/api"
	cmdApi "raraelachambr/cli/pkg/cmd/api"
)

func main() {
	token := os.Getenv("GH_TOKEN")
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}

	tokenSource := api.NewStaticTokenSource(token)
	httpClient := api.NewHTTPClient(tokenSource, "api.github.com", nil)

	endpoint := "https://api.github.com/user"
	if len(os.Args) > 1 {
		endpoint = os.Args[1]
	}

	err := cmdApi.RunApi(context.Background(), &cmdApi.ApiOptions{
		HTTPClient: httpClient,
		Paginate:   true,
		Endpoint:   endpoint,
		Writer:     os.Stdout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
