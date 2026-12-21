package action

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	body, err := GeneratePullRequestBody("", "<actions></actions>")
	require.NoError(t, err)
	assert.Contains(t, body, "<actions></actions>")
	assert.NotContains(t, body, truncatedReportNote)
}

func TestGeneratePullRequestBodyTruncatesReportCleanly(t *testing.T) {
	report := longXMLReport()
	require.Greater(t, utf8.RuneCountInString(report), maxCharactersPerMessage)

	body, err := GeneratePullRequestBody("Some description", report)
	require.NoError(t, err)

	assert.LessOrEqual(t, utf8.RuneCountInString(body), maxCharactersPerMessage)
	assert.Contains(t, body, "Some description")
	assert.Contains(t, body, "Created automatically by")
	assert.True(t, strings.HasSuffix(strings.TrimSpace(body), "</table>"))
	assert.Contains(t, body, truncatedReportNote)

	start := strings.Index(body, "<actions>")
	end := strings.Index(body, truncatedReportNote)
	require.True(t, start >= 0 && end > start)
	assertWellFormedXML(t, body[start:end])
}

func TestGeneratePullRequestBodyMarkdownClosesCodeFence(t *testing.T) {
	body, err := GeneratePullRequestBodyMarkdown("", longMarkdownReport())
	require.NoError(t, err)

	assert.LessOrEqual(t, utf8.RuneCountInString(body), maxCharactersPerMessage)
	assert.Contains(t, body, "Created automatically by [Updatecli]")
	assert.Contains(t, body, truncatedReportNote)

	report := body[:strings.Index(body, truncatedReportNote)]
	assert.Equal(t, 0, strings.Count(report, "```")%2)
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, closeOpenElements(tt.input))
		})
	}
}
