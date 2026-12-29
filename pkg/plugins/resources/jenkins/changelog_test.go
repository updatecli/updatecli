package jenkins

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/mavenmetadata"
)

// changelogVersions mixes both release lines, as the Jenkins Maven metadata does.
var changelogVersions = []string{
	"2.0-rc-1", "2.32", "2.32.1", "2.32.2", "2.32.3", "2.33", "2.200", "2.579", "2.580", "2.580.1", "2.580.2", "2.581", "2.582",
}

func TestJenkins_Changelog(t *testing.T) {
	tests := []struct {
		name string
		sut  Jenkins
		from string
		to   string
		want *result.Changelogs
	}{
		{
			name: "Normal case with stable changelog",
			from: "2.32.2",
			to:   "2.32.2",
			sut: Jenkins{
				spec: Spec{Release: STABLE},
			},
			want: &result.Changelogs{
				{
					Title: "2.32.2",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.32.2/\n",
					URL:   "https://www.jenkins.io/changelog/2.32.2/",
				},
			},
		},
		{
			name: "Version range case with stable changelog",
			from: "2.32.1",
			to:   "2.32.2",
			sut: Jenkins{
				spec: Spec{Release: STABLE},
			},
			want: &result.Changelogs{
				{
					Title: "2.32.2",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.32.2/\n",
					URL:   "https://www.jenkins.io/changelog/2.32.2/",
				},
			},
		},
		{
			name: "Case with unknown baseline",
			from: "xxx",
			to:   "2.32.2",
			sut: Jenkins{
				spec: Spec{Release: STABLE},
			},
			want: &result.Changelogs{
				{
					Title: "2.32.2",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.32.2/\n",
					URL:   "https://www.jenkins.io/changelog/2.32.2/",
				},
			},
		},
		{
			name: "Normal case with weekly changelog",
			from: "2.200",
			to:   "2.200",
			sut: Jenkins{
				spec: Spec{Release: WEEKLY},
			},
			want: &result.Changelogs{
				{
					Title: "2.200",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.200/\n",
					URL:   "https://www.jenkins.io/changelog/2.200/",
				},
			},
		},
		{
			name: "Weekly range leaves out LTS releases and the current version",
			from: "2.579",
			to:   "2.582",
			sut: Jenkins{
				spec: Spec{Release: WEEKLY},
			},
			want: &result.Changelogs{
				{
					Title: "2.582",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.582/\n",
					URL:   "https://www.jenkins.io/changelog/2.582/",
				},
				{
					Title: "2.581",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.581/\n",
					URL:   "https://www.jenkins.io/changelog/2.581/",
				},
				{
					Title: "2.580",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.580/\n",
					URL:   "https://www.jenkins.io/changelog/2.580/",
				},
			},
		},
		{
			name: "Stable range spans LTS baselines",
			from: "2.32.2",
			to:   "2.580.1",
			sut: Jenkins{
				spec: Spec{Release: STABLE},
			},
			want: &result.Changelogs{
				{
					Title: "2.580.1",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.580.1/\n",
					URL:   "https://www.jenkins.io/changelog/2.580.1/",
				},
				{
					Title: "2.32.3",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.32.3/\n",
					URL:   "https://www.jenkins.io/changelog/2.32.3/",
				},
			},
		},
		{
			name: "Weekly range starting from an LTS release",
			from: "2.580.1",
			to:   "2.582",
			sut: Jenkins{
				spec: Spec{Release: WEEKLY},
			},
			want: &result.Changelogs{
				{
					Title: "2.582",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.582/\n",
					URL:   "https://www.jenkins.io/changelog/2.582/",
				},
				{
					Title: "2.581",
					Body:  "Jenkins changelog is available at: https://www.jenkins.io/changelog/2.581/\n",
					URL:   "https://www.jenkins.io/changelog/2.581/",
				},
			},
		},
		{
			name: "Case without any version",
			sut: Jenkins{
				spec: Spec{Release: WEEKLY},
			},
			want: nil,
		},
		{
			name: "Error case with wong input release version",
			from: "xxx",
			to:   "yyy",
			sut: Jenkins{
				spec: Spec{Release: STABLE},
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j, err := New(tt.sut.spec)
			require.NoError(t, err)
			j.mavenMetaHandler = &mavenmetadata.MockMetadataHandler{Versions: changelogVersions}
			got := j.Changelog(tt.from, tt.to)

			assert.Equal(t, tt.want, got)
		})
	}
}
