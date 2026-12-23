// Package gitlogtest fakes a forge for the changelog tests.
package gitlogtest

import (
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/plumbing/transport/file"
	"github.com/updatecli/updatecli/pkg/core/tmp"
)

// Forge serves a git repository over https.
type Forge struct {
	// Private denies requests without credentials.
	Private bool
	// Requests counts the reads of the repository.
	Requests int

	directory string
}

// Install serves the repository in directory for every https git URL until the test ends.
func Install(t *testing.T, directory string) *Forge {
	t.Helper()

	forge := &Forge{directory: directory}
	previousTransport, previousDirectory := client.Protocols["https"], tmp.Directory
	client.InstallProtocol("https", forge)
	tmp.Directory = t.TempDir()
	t.Cleanup(func() {
		client.InstallProtocol("https", previousTransport)
		tmp.Directory = previousDirectory
	})

	return forge
}

func (f *Forge) NewUploadPackSession(endpoint *transport.Endpoint, auth transport.AuthMethod) (transport.UploadPackSession, error) {
	f.Requests++
	if f.Private && auth == nil && endpoint.Password == "" {
		return nil, transport.ErrAuthenticationRequired
	}
	return file.DefaultClient.NewUploadPackSession(&transport.Endpoint{Protocol: "file", Path: f.directory}, nil)
}

func (f *Forge) NewReceivePackSession(*transport.Endpoint, transport.AuthMethod) (transport.ReceivePackSession, error) {
	return nil, transport.ErrAuthenticationRequired
}
