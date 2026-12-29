package updatecli

const (
	// manifestTemplate is the Go template used to generate Fleet manifests
	manifestTemplate string = `name: '{{ .ManifestName }}'
{{- if .ActionID }}
actions:
  {{ .ActionID }}:
    title: '{{ .TargetName }}'
{{ end }}
sources:
  version:
    name: '{{ .SourceVersionName }}'
    kind: 'updatecli/policy'
    spec:
      name: '{{ .PolicyName }}'
      versionfilter:
        kind: '{{ .SourceVersionFilterKind }}'
        pattern: '{{ .SourceVersionFilterPattern }}'
{{- if or (eq .SourceVersionFilterKind "regex/semver") (eq .SourceVersionFilterKind "regex/time") }}
        regex: '{{ .SourceVersionFilterRegex }}'
{{- end }}
  digest:
    name: '{{ .SourceDigestName }}'
    kind: 'updatecli/policy'
    dependson:
     - version
    spec:
      name: '{{ .PolicyName }}'
      version: '{{ .SourceDigestTag }}'
      digest: true
targets:
  compose:
    name: '{{ .TargetName }}'
    kind: 'yaml'
{{- if .ScmID }}
    scmid: '{{ .ScmID }}'
{{ end }}
    spec:
      file: '{{ .File }}'
      key: '{{ .TargetKey }}'
    transformers:
      - addprefix: '{{ .PolicyName }}:'
    sourceid: 'digest'
`
)
