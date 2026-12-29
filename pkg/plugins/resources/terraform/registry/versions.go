package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"sort"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

type versionItem struct {
	Version string `json:"version"`
}

type moduleVersionListingItem struct {
	Source   string        `json:"source"`
	Versions []versionItem `json:"versions"`
}

type moduleVersionListing struct {
	Modules []moduleVersionListingItem `json:"modules"`
}

func (m *moduleVersionListing) versions() (versions []versionItem, err error) {
	if len(m.Modules) != 1 {
		return nil, fmt.Errorf("did not received exactly one module from the api")
	}
	return m.Modules[0].Versions, nil
}

func (m *moduleVersionListing) scm() (scm string, err error) {
	if len(m.Modules) != 1 {
		return "", fmt.Errorf("did not received exactly one module from the api")
	}
	return m.Modules[0].Source, nil
}

type providerVersionListing struct {
	Versions []versionItem `json:"versions"`
}

func (m *providerVersionListing) versions() (versions []versionItem, err error) {
	return m.Versions, nil
}

func (m *providerVersionListing) scm() (scm string, err error) {
	return "", nil
}

type versionListing interface {
	versions() (versions []versionItem, err error)
	scm() (scm string, err error)
}

func (t *TerraformRegistry) versions(ctx context.Context) (versions []string, err error) {
	req, err := http.NewRequestWithContext(ctx, "GET", t.registryAddress.API(), nil)
	if err != nil {
		return nil, err
	}

	res, err := t.webClient.Do(req)
	if err != nil {
		return nil, err
	}

	defer res.Body.Close()
	if res.StatusCode >= 400 {
		body, _ := httputil.DumpResponse(res, false)
		log.Debugf("\n%v\n", string(body))
		// A missing module or provider is not an error, a condition reports it as not met.
		if res.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("terraform registry returned HTTP %d for %q", res.StatusCode, redact.URL(req.URL.String()))
	}

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}

	var versionListing versionListing
	switch t.registryAddress.registryType {
	case TypeProvider:
		versionListing = &providerVersionListing{}
	case TypeModule:
		versionListing = &moduleVersionListing{}
	default:
		log.Errorf("unknown registry type %q", t.registryAddress.registryType)
		return []string{}, err
	}

	err = json.Unmarshal(data, versionListing)
	if err != nil {
		return nil, err
	}

	var rawVersions []versionItem

	rawVersions, err = versionListing.versions()
	if err != nil {
		return nil, err
	}

	versions = make([]string, len(rawVersions))
	for i, version := range rawVersions {
		versions[i] = version.Version
	}

	sort.Strings(versions)
	t.Version, err = t.versionFilter.Search(versions)
	if err != nil {
		return nil, err
	}

	t.scm, err = versionListing.scm()
	if err != nil {
		return nil, err
	}

	return versions, nil
}
