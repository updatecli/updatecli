// Package tangled implements a Tangled SCM using Git over SSH.
package tangled

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/tmp"
	"github.com/updatecli/updatecli/pkg/plugins/resources/tangled/client"
	"github.com/updatecli/updatecli/pkg/plugins/scms/git/commit"
	"github.com/updatecli/updatecli/pkg/plugins/scms/git/sign"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

const Kind = "tangled"

// Spec configures a Tangled repository. Git verifies host keys against known_hosts.
type Spec struct {
	client.RepoSpec `yaml:",inline" mapstructure:",squash"`
	// "knot" is the SSH hostname, optionally with a port. Defaults to tangled.org.
	Knot string `yaml:",omitempty"`
	// "sshkey" is an unencrypted OpenSSH or PEM private key, optionally
	// base64-encoded. Use '{{ requiredEnv "UPDATECLI_SSH_KEY" | quote }}'
	// as a template expression to keep the key out of the manifest file.
	SSHKey string `yaml:",omitempty"`
	// "sshkeypath" is a private key file. Set either sshkey or sshkeypath,
	// or omit both to use the SSH agent.
	SSHKeyPath string `yaml:",omitempty"`
	// "branch" is the target branch. Defaults to main.
	Branch string `yaml:",omitempty"`
	// "workingbranch" creates a separate branch per pipeline. Defaults to true.
	// Restrict pushes to these branches to the automation account. Recovery
	// uses their commit history to publish missing reviews under the action's
	// identity; a Git author name and email do not prove who pushed a commit.
	WorkingBranch          *bool   `yaml:",omitempty"`
	WorkingBranchPrefix    *string `yaml:",omitempty"`
	WorkingBranchSeparator *string `yaml:",omitempty"`
	// "force" allows resetting a diverged working branch and pushing with a lease.
	// Defaults to true for working branches and false for direct pushes.
	Force *bool `yaml:",omitempty"`
	// "directory" is the local checkout. Defaults to a temporary directory.
	Directory     string        `yaml:",omitempty"`
	User          string        `yaml:",omitempty"`
	Email         string        `yaml:",omitempty"`
	CommitMessage commit.Commit `yaml:",omitempty"`
	// "gpg" configures commit signing independently of SSH authentication.
	// Updatecli does not inherit the user's global commit.gpgSign preference.
	GPG sign.GPGSpec `yaml:",omitempty"`
}

type Tangled struct {
	Spec      Spec
	working   string
	force     bool
	temporary bool
}

var knotHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*(:[0-9]+)?$`)

func New(raw any, pipelineID string) (*Tangled, error) {
	var s Spec
	if err := mapstructure.Decode(raw, &s); err != nil {
		return nil, err
	}
	if err := s.RepoSpec.Validate(); err != nil {
		return nil, err
	}
	s.Knot = cmp.Or(s.Knot, "tangled.org")
	if !knotHost.MatchString(s.Knot) {
		return nil, fmt.Errorf("invalid Tangled SSH host %q", s.Knot)
	}
	if _, port, ok := strings.Cut(s.Knot, ":"); ok {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil, fmt.Errorf("invalid Tangled SSH port %q", port)
		}
	}
	if s.SSHKeyPath != "" {
		if s.SSHKey != "" {
			return nil, fmt.Errorf("sshkey and sshkeypath are mutually exclusive")
		}
		key, err := filepath.Abs(s.SSHKeyPath)
		if err != nil {
			return nil, err
		}
		s.SSHKeyPath = key
	}
	s.Branch = cmp.Or(s.Branch, "main")
	s.User = cmp.Or(s.User, gitgeneric.DefaultGitCommitUserName)
	s.Email = cmp.Or(s.Email, gitgeneric.DefaultGitCommitEmailAddress)
	temporary := s.Directory == ""
	if temporary {
		origin := sha256.Sum256([]byte((&Tangled{Spec: s}).GetURL()))
		s.Directory = filepath.Join(tmp.Directory, Kind, fmt.Sprintf("%x", origin[:16]))
	}
	g := &Tangled{Spec: s, working: s.Branch, temporary: temporary}
	if pipelineID != "" && (s.WorkingBranch == nil || *s.WorkingBranch) {
		prefix, sep := "updatecli", "_"
		if s.WorkingBranchPrefix != nil {
			prefix = *s.WorkingBranchPrefix
		}
		if s.WorkingBranchSeparator != nil {
			sep = *s.WorkingBranchSeparator
		}
		g.working = (gitgeneric.GoGit{}).SanitizeBranchName(strings.Join([]string{prefix, s.Branch, pipelineID}, sep))
		if g.working == s.Branch {
			return nil, fmt.Errorf("Tangled working branch equals target branch")
		}
	}
	for _, name := range []string{s.Branch, g.working} {
		if plumbing.ValidateBranchName(name) != nil {
			return nil, fmt.Errorf("invalid Tangled branch %q", name)
		}
	}
	g.force = g.working != s.Branch
	if s.Force != nil {
		g.force = *s.Force
	}
	if s.CommitMessage.IsSquash() && g.working == s.Branch {
		return nil, fmt.Errorf("squashing Tangled commits requires a working branch")
	}
	return g, nil
}

func (g *Tangled) GetBranches() (string, string, string) {
	return g.Spec.Branch, g.working, g.Spec.Branch
}
func (g *Tangled) GetDirectory() string { return g.Spec.Directory }
func (g *Tangled) GetURL() string {
	path := g.Spec.Owner + "/" + g.Spec.Repository
	if strings.Contains(g.Spec.Knot, ":") {
		return "ssh://git@" + g.Spec.Knot + "/" + path
	}
	return "git@" + g.Spec.Knot + ":" + path
}
func (g *Tangled) Summary() string {
	return fmt.Sprintf("%s/%s/%s@%s", g.Spec.Knot, g.Spec.Owner, g.Spec.Repository, g.Spec.Branch)
}
