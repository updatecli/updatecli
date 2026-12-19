package cve

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"
)

type advisory struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	ReleaseDate string `json:"release_date"`
}

type affectedPackage struct {
	Name       string          `json:"name"`
	Platform   string          `json:"platform"`
	Repository json.RawMessage `json:"opt_in_repo"`
	Status     string          `json:"status"`
	Advisories []advisory      `json:"advisories"`
}

type summary struct {
	statuses    map[string]bool
	details     []string
	releaseDate string
	advisories  map[string]advisory
}

func (s summary) status() string {
	for _, status := range []string{noFix, pending, fixed} {
		if s.statuses[status] {
			return status
		}
	}
	return unaffected
}

func (c *CVE) lookup(ctx context.Context, id string) (summary, error) {
	var record struct {
		ID       string            `json:"cve_id"`
		Packages []affectedPackage `json:"affected_packages"`
	}
	if !cveID.MatchString(id) {
		return summary{}, fmt.Errorf("expected a CVE identifier, got %q", id)
	}
	endpoint, err := url.JoinPath(c.Spec.URL, url.PathEscape(id+".json"))
	if err != nil {
		return summary{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return summary{}, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return summary{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return summary{}, fmt.Errorf("fetching %s: %s", id, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return summary{}, err
	}
	if err = json.Unmarshal(data, &record); err != nil {
		return summary{}, fmt.Errorf("decoding %s: %w", id, err)
	}
	if record.ID != id {
		return summary{}, fmt.Errorf("requested %s, received %q", id, record.ID)
	}
	return c.Spec.summarize(record.Packages)
}

func (s Spec) summarize(packages []affectedPackage) (summary, error) {
	out := summary{statuses: map[string]bool{}, advisories: map[string]advisory{}}
	found := map[string]bool{}
	for _, p := range packages {
		if p.Platform == "" || p.Name == "" {
			return summary{}, fmt.Errorf("missing platform or package name")
		}
		if p.Platform != platforms[s.Product] || (len(s.Packages) > 0 && !slices.Contains(s.Packages, p.Name)) {
			continue
		}
		// AWS explicitly uses null for Core. A missing field must not select Core.
		var repo *string
		if err := json.Unmarshal(p.Repository, &repo); err != nil || (repo != nil && *repo == "") {
			return summary{}, fmt.Errorf("invalid opt_in_repo for %s", p.Name)
		}
		repository := "core"
		if repo != nil {
			repository = *repo
		}
		if s.Repository != "" && s.Repository != repository {
			continue
		}
		found[p.Name] = true
		detail := fmt.Sprintf("%s/%s: %s", repository, p.Name, p.Status)
		switch p.Status {
		case "Fixed":
			if len(p.Advisories) == 0 {
				return summary{}, fmt.Errorf("%s without an advisory", detail)
			}
			first := ""
			for _, a := range p.Advisories {
				_, err := time.Parse(time.DateOnly, a.ReleaseDate)
				link, linkErr := url.Parse(a.URL)
				if err != nil || a.ID == "" || linkErr != nil || link.Scheme != "https" || link.Hostname() == "" {
					return summary{}, fmt.Errorf("invalid advisory for %s", detail)
				}
				if first == "" || a.ReleaseDate < first {
					first = a.ReleaseDate
				}
				if previous, ok := out.advisories[a.ID]; ok && previous != a {
					return summary{}, fmt.Errorf("conflicting data for advisory %s", a.ID)
				}
				out.advisories[a.ID] = a
				detail += " " + a.ID
			}
			out.releaseDate = max(out.releaseDate, first)
			out.statuses[fixed] = true
		case "PendingFix":
			out.statuses[pending] = true
		case "NotAffected":
			out.statuses[unaffected] = true
		case "NoFixPlanned":
			out.statuses[noFix] = true
		default:
			return summary{}, fmt.Errorf("unknown package status for %s", detail)
		}
		out.details = append(out.details, detail)
	}
	for _, name := range s.Packages {
		if !found[name] {
			return summary{}, fmt.Errorf("package %q missing for %s in selected repositories", name, s.Product)
		}
	}
	if len(found) == 0 {
		return summary{}, fmt.Errorf("no matching packages for %s", s.Product)
	}
	return out, nil
}
