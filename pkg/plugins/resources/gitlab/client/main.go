package client

import (
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/httpclient"
	gitlab "gitlab.com/gitlab-org/api/client-go"
	"golang.org/x/time/rate"
)

const (

	// GITLABDOMAIN defines the default gitlab url
	GITLABDOMAIN string = "gitlab.com"
)

type Client *gitlab.Client

func New(s Spec) (Client, error) {
	var client *gitlab.Client
	var err error

	url := EnsureValidURL(s.URL)

	/*
		The client's default limiter derives its rate from the first response's
		Ratelimit-Limit header, assuming a per minute value. gitlab.com also answers
		unauthenticated calls with throttles that don't follow that unit, such as
		unauthenticated_traffic_per_ip reporting a limit of 1, which throttles the
		client to one request every ninety seconds. Rate limiting is left to the
		server instead, as the updatecli HTTP client retries 429 responses, waiting
		until the time given by the Retry-After or Ratelimit-Reset header.

		Retries are handled by the updatecli HTTP client alone, so the GitLab client
		ones are disabled to avoid stacking both. It doesn't retry a write that may
		have reached the server, so a merge request, branch, tag or release isn't
		created twice. The client also writes, so it bypasses the HTTP cache.
	*/
	client, err = gitlab.NewClient(
		s.Token,
		gitlab.WithBaseURL(url),
		gitlab.WithHTTPClient(httpclient.NewUncachedRetryClient()),
		gitlab.WithoutRetries(),
		gitlab.WithUserAgent(httpclient.UserAgent()),
		gitlab.WithCustomLimiter(rate.NewLimiter(rate.Inf, 0)),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create GitLab client: %w", err)
	}

	return client, nil
}

// InstanceURL returns the url of the GitLab instance from a url that may name its
// API, such as https://gitlab.example.com/gitlab/api/v4, which the GitLab client
// accepts too. A deployment sub-path is kept, and a url without the suffix is
// returned unchanged.
func InstanceURL(u string) string {
	trimmed := strings.TrimRight(u, "/")
	if instance, found := strings.CutSuffix(trimmed, "/api/v4"); found {
		return instance
	}
	return u
}

// EnsureValidURL ensures that the url has a scheme, gitlab.com being the default.
func EnsureValidURL(u string) string {
	if u == "" {
		u = GITLABDOMAIN
	}

	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		u = "https://" + u
	}

	return u
}
