package action

import (
	"bytes"
	"encoding/xml"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/updatecli/updatecli/pkg/plugins/utils/truncate"
)

// PULLREQUESTBODYTEMPLATE is the template used as a Pull Request description
// Please note that triple backticks are concatenated with the literals, as they cannot be escaped
const PULLREQUESTBODYTEMPLATE = `
{{ if .PreDescription }}
{{ .PreDescription }}

---

{{ end }}

{{ .Report }}

---

<table>
  <tr>
    <td width="77">
      <img src="https://www.updatecli.io/images/updatecli.png" alt="Updatecli logo" width="50" height="50" />
    </td>
    <td>
      <p>
        Created automatically by <a href="https://www.updatecli.io/">Updatecli</a>
      </p>
      <details><summary>Options:</summary>
        <br />
        <p>Most of Updatecli configuration is done via <a href="https://www.updatecli.io/docs/prologue/quick-start/">its manifest(s)</a>.</p>
        <ul>
          <li>If you close this pull request, Updatecli will automatically reopen it, the next time it runs.</li>
          <li>If you close this pull request and delete the base branch, Updatecli will automatically recreate it, erasing all previous commits made.</li>
        </ul>
        <p>
          Feel free to report any issues at <a href="https://github.com/updatecli/updatecli/issues">github.com/updatecli/updatecli</a>.<br />
          If you find this tool useful, do not hesitate to star <a href="https://github.com/updatecli/updatecli/stargazers">our GitHub repository</a> as a sign of appreciation, and/or to tell us directly on our <a href="https://matrix.to/#/#Updatecli_community:gitter.im">chat</a>!
        </p>
      </details>
    </td>
  </tr>
</table>

`

const PULLREQUESTBODYTEMPLATEMARKDOWN = `
{{ if .PreDescription }}
{{ .PreDescription }}

---

{{ end }}

{{ .Report }}

---

Created automatically by [Updatecli](https://www.updatecli.io/)

Most of Updatecli configuration is done via [its manifest(s)](https://www.updatecli.io/docs/prologue/quick-start/).

* If you close this pull request, Updatecli will automatically reopen it, the next time it runs.
* If you close this pull request and delete the base branch, Updatecli will automatically recreate it, erasing all previous commits made.

Feel free to report any issues at [github.com/updatecli/updatecli](https://github.com/updatecli/updatecli/issues).
If you find this tool useful, do not hesitate to star [our GitHub repository](https://github.com/updatecli/updatecli/stargazers) as a sign of appreciation, and/or to tell us directly on our [chat](https://matrix.to/#/#Updatecli_community:gitter.im)!
`

// GitHub Issues/PRs messages have a max size limit on the
// message body payload.
// `body is too long (maximum is 65536 characters)`.
// To avoid that, we ensure to cap the message to 65k chars.
const maxCharactersPerMessage = 65000

// truncatedReportNote is appended to a report that was shortened to fit in the body
const truncatedReportNote = "\n\n_The report was truncated because it exceeds the maximum pull request description size._\n"

// GeneratePullRequestBody generates the Pull Request's body based on PULLREQUESTBODYTEMPLATE
func GeneratePullRequestBody(Description, Report string) (string, error) {
	return generatePullRequestBodyFromTemplate(Description, Report, PULLREQUESTBODYTEMPLATE, closeOpenElements)
}

// GeneratePullRequestBodyMarkdown generates the Pull Request's body based on PULLREQUESTBODYTEMPLATEMARKDOWN
func GeneratePullRequestBodyMarkdown(Description, Report string) (string, error) {
	return generatePullRequestBodyFromTemplate(Description, Report, PULLREQUESTBODYTEMPLATEMARKDOWN, closeOpenCodeFence)
}

// generatePullRequestBodyFromTemplate generates the Pull Request's from provided template.
// When the body is too long, the report is shortened so the description and the footer are kept,
// and closeReport closes whatever the cut left open.
func generatePullRequestBodyFromTemplate(Description, Report, Template string, closeReport func(string) string) (string, error) {
	body, err := renderPullRequestBody(Description, Report, Template)
	if err != nil {
		return "", err
	}

	bodyLength := utf8.RuneCountInString(body)
	if bodyLength <= maxCharactersPerMessage {
		return body, nil
	}

	// Leave room for the note and for the closing tags or fence added after the cut.
	const closingReserve = 512
	budget := maxCharactersPerMessage - (bodyLength - utf8.RuneCountInString(Report)) -
		utf8.RuneCountInString(truncatedReportNote) - closingReserve

	if budget > 0 {
		body, err = renderPullRequestBody(Description, truncateReport(Report, budget, closeReport), Template)
		if err != nil {
			return "", err
		}
	}

	// Still too long, for example because of a very long description.
	return truncate.String(body, maxCharactersPerMessage), nil
}

// truncateReport keeps at most length runes of report, cut at a line boundary when possible,
// closes what the cut left open and appends truncatedReportNote.
func truncateReport(report string, length int, closeReport func(string) string) string {
	kept := string([]rune(report)[:length])
	if i := strings.LastIndex(kept, "\n"); i > 0 {
		kept = kept[:i]
	}

	return closeReport(kept) + truncatedReportNote
}

// closeOpenElements appends the end tags of the elements left open in a truncated XML/HTML report.
func closeOpenElements(report string) string {
	decoder := xml.NewDecoder(strings.NewReader(report))
	decoder.Strict = false
	decoder.AutoClose = xml.HTMLAutoClose

	var open []string
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.StartElement:
			open = append(open, t.Name.Local)
		case xml.EndElement:
			for i := len(open) - 1; i >= 0; i-- {
				if open[i] == t.Name.Local {
					open = open[:i]
					break
				}
			}
		}
	}

	var sb strings.Builder
	sb.WriteString(report)
	for i := len(open) - 1; i >= 0; i-- {
		sb.WriteString("\n</" + open[i] + ">")
	}
	return sb.String()
}

// closeOpenCodeFence closes a markdown code block left open in a truncated report.
func closeOpenCodeFence(report string) string {
	fences := 0
	for _, line := range strings.Split(report, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fences++
		}
	}
	if fences%2 == 1 {
		return report + "\n```"
	}
	return report
}

// renderPullRequestBody executes the pull request body template
func renderPullRequestBody(Description, Report, Template string) (string, error) {
	t := template.Must(template.New("pullRequest").Parse(Template))

	buffer := new(bytes.Buffer)

	type params struct {
		Report         string
		PreDescription string
	}

	err := t.Execute(buffer, params{
		PreDescription: Description,
		Report:         Report,
	})
	if err != nil {
		return "", err
	}

	return buffer.String(), nil
}
