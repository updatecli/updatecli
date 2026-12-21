package cve

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMixedStatuses(t *testing.T) {
	spec := Spec{Product: "AL2023"}
	pkg := func(status string, advisories ...advisory) affectedPackage {
		return affectedPackage{Name: "kernel", Platform: "amzn2023", Repository: []byte("null"), Status: status, Advisories: advisories}
	}
	a := advisory{"ALAS2023-2023-070", "https://alas.aws.amazon.com/AL2023/ALAS2023-2023-070.html", "2023-02-17"}
	later := advisory{"ALAS2023-2023-090", "https://alas.aws.amazon.com/AL2023/ALAS2023-2023-090.html", "2023-03-01"}
	first := pkg("Fixed", later, a)
	for _, tt := range []struct{ status, want string }{
		{"PendingFix", pending}, {"NotAffected", fixed}, {"NoFixPlanned", noFix},
	} {
		other := pkg(tt.status)
		other.Name = "kernel6.12"
		info, err := spec.summarize([]affectedPackage{first, other})
		require.NoError(t, err)
		require.Equal(t, tt.want, info.status())
		require.Equal(t, a.ReleaseDate, info.releaseDate)
	}
	for _, invalid := range []affectedPackage{
		pkg("Fixed"), pkg("Unexpected"), pkg("Fixed", advisory{}),
		{Name: "kernel", Platform: "amzn2023", Status: "NotAffected"},
	} {
		_, err := spec.summarize([]affectedPackage{first, invalid})
		require.Error(t, err)
	}
}
