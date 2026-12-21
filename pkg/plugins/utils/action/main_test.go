package action

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/reports"
)

func longXMLReport() string {
	return `<actions>
    <action id="1234">
        <h3>Bump dependency</h3>
        <details id="target">
            <summary>Update version</summary>
            <details>
                <summary>v2.0.0</summary>
                <pre>` + strings.Repeat("A release note line &amp; more\n", 4000) + `</pre>
            </details>
        </details>
    </action>
</actions>`
}

func longMarkdownReport() string {
	return "# Bump dependency\n\n## Update version\n\n### v2.0.0\n\n```\n" +
		strings.Repeat("A release note line\n", 5000) + "```\n"
}

func assertWellFormedXML(t *testing.T, s string) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			return
		}
		require.NoError(t, err)
	}
}

func TestGeneratePullRequestBodyKeepsShortReport(t *testing.T) {
	body, err := GeneratePullRequestBody("", "<actions></actions>", false)
	require.NoError(t, err)
	assert.Contains(t, body, "<actions></actions>")
	assert.NotContains(t, body, truncatedReportNote)
}

func TestGeneratePullRequestBodyTruncatesReportCleanly(t *testing.T) {
	report := longXMLReport()
	require.Greater(t, utf8.RuneCountInString(report), maxCharactersPerMessage)

	body, err := GeneratePullRequestBody("Some description", report, false)
	require.NoError(t, err)

	assert.LessOrEqual(t, utf8.RuneCountInString(body), maxCharactersPerMessage)
	assert.Contains(t, body, "Some description")
	assert.Contains(t, body, "Created automatically by")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(body), "</table>"))
	assert.Contains(t, body, truncatedReportNote)

	start := strings.Index(body, "<actions>")
	require.GreaterOrEqual(t, start, 0)
	end := start + strings.Index(body[start:], "\n---\n")
	require.Greater(t, end, start)
	assertWellFormedXML(t, body[start:end])
	// The note goes after the footer separator, out of the report.
	assert.Greater(t, strings.Index(body, truncatedReportNote), end)
}

func TestGeneratePullRequestBodyMarkdownClosesCodeFence(t *testing.T) {
	body, err := GeneratePullRequestBodyMarkdown("", longMarkdownReport(), false)
	require.NoError(t, err)

	assert.LessOrEqual(t, utf8.RuneCountInString(body), maxCharactersPerMessage)
	assert.Contains(t, body, "Created automatically by [Updatecli]")
	assert.Contains(t, body, truncatedReportNote)

	end := strings.Index(body, "\n---\n")
	require.Greater(t, end, 0)
	assert.Equal(t, 0, strings.Count(body[:end], "```")%2)
	assert.Greater(t, strings.Index(body, truncatedReportNote), end)
}

func TestGeneratePullRequestBodyUnchangedWhenNotTruncated(t *testing.T) {
	body, err := GeneratePullRequestBodyMarkdown("", "# report", false)
	require.NoError(t, err)
	assert.Contains(t, body, "# report\n\n---\n\nCreated automatically by")
}

func TestGeneratePullRequestBodyKeepsTruncatedNote(t *testing.T) {
	body, err := GeneratePullRequestBody("", "<actions></actions>", true)
	require.NoError(t, err)
	assert.Contains(t, body, "<actions></actions>")
	assert.Contains(t, body, truncatedReportNote)

	body, err = GeneratePullRequestBodyMarkdown("", "# report", true)
	require.NoError(t, err)
	assert.Contains(t, body, "# report")
	assert.Contains(t, body, truncatedReportNote)
}

func TestGeneratePullRequestBodyKeepsTruncatedNoteWhenStillTooLong(t *testing.T) {
	body, err := GeneratePullRequestBody("", longXMLReport(), true)
	require.NoError(t, err)
	assert.LessOrEqual(t, utf8.RuneCountInString(body), maxCharactersPerMessage)
	assert.Equal(t, 1, strings.Count(body, truncatedReportNote))
	assert.True(t, strings.HasSuffix(strings.TrimSpace(body), "</table>"))
}

// A body generated from a truncated report parses back into a well formed report,
// and merging it may keep the cut text, so the note must survive the merge.
func TestTruncatedNoteSurvivesMerge(t *testing.T) {
	longReport := reports.Action{
		ID:    "action",
		Title: "title",
		Targets: []reports.ActionTarget{{
			ID:    "target",
			Title: "Update version",
			Changelogs: []reports.ActionTargetChangelog{{
				Title:       "v2.0.0",
				Description: strings.Repeat("A release note line\n", 5000),
			}},
		}},
	}
	shortReport := longReport
	shortReport.Targets = []reports.ActionTarget{{ID: "target", Title: "Update version"}}

	t.Run("xml", func(t *testing.T) {
		previousBody, err := GeneratePullRequestBody("", longReport.ToActionsString(), false)
		require.NoError(t, err)
		require.True(t, IsReportTruncated(previousBody))

		merged := reports.MergeFromString(previousBody, shortReport.ToActionsString())
		body, err := GeneratePullRequestBody("", merged, IsReportTruncated(previousBody))
		require.NoError(t, err)
		assert.Contains(t, body, truncatedReportNote)
	})

	t.Run("markdown", func(t *testing.T) {
		previousBody, err := GeneratePullRequestBodyMarkdown("", longReport.ToActionsMarkdownString(), false)
		require.NoError(t, err)
		require.True(t, IsReportTruncated(previousBody))

		merged, err := reports.MergeFromMarkdown(previousBody, shortReport.ToActionsMarkdownString())
		require.NoError(t, err)
		body, err := GeneratePullRequestBodyMarkdown("", merged, IsReportTruncated(previousBody))
		require.NoError(t, err)
		assert.Contains(t, body, truncatedReportNote)
	})
}

func TestIsReportTruncated(t *testing.T) {
	body, err := GeneratePullRequestBody("", "<actions></actions>", false)
	require.NoError(t, err)
	assert.False(t, IsReportTruncated(body))
	assert.False(t, IsReportTruncated(""))
}

func TestCloseOpenCodeFence(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"closed", "```\nx\n```\ntext", "```\nx\n```\ntext"},
		{"open", "```\nx", "```\nx\n```"},
		{"info string inside block", "```\n```not-a-close\n```\ntext", "```\n```not-a-close\n```\ntext"},
		{"longer fence", "````\n```\nx", "````\n```\nx\n````"},
		{"tilde fence", "~~~\n```\nx", "~~~\n```\nx\n~~~"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, closeOpenCodeFence(tt.input))
		})
	}
}

func TestCloseOpenElements(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"closed", "<a><b>x</b></a>", "<a><b>x</b></a>"},
		{"open", "<a>\n<b>x", "<a>\n<b>x\n</b>\n</a>"},
		{"self-closing", "<a><br/>", "<a><br/>\n</a>"},
		{"incomplete tag", "<a>\n<b>x</b>\n<acti", "<a>\n<b>x</b>\n\n</a>"},
		{"link element", "<actions><action><link>http://x</link><p>d2 cut", "<actions><action><link>http://x</link><p>d2 cut\n</p>\n</action>\n</actions>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, closeOpenElements(tt.input))
		})
	}
}
