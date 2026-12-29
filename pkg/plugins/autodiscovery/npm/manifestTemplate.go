package npm

import (
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/vulnerability"
)

var (
	// manifestTemplate is the Go template used to generate Fleet manifests
	manifestTemplate string = `name: '{{ .ManifestName }}'
sources:
  {{ .SourceID }}:
    name: '{{ .SourceName }}'
    kind: '{{ .SourceKind }}'
    spec:
{{- if .Vulnerability }}
      ecosystem: 'npm'
      name: '{{ .SourceNPMName }}'
      version: '{{ .CurrentVersion }}'
{{- template "vulnerability" .Vulnerability }}
conditions:
  vulnerable:
    name: 'Test if "{{ .SourceNPMName }}" package version {{ .CurrentVersion }} has known vulnerabilities'
    kind: 'vulnerability/osv'
    disablesourceinput: true
    failwhen: true
    spec:
      ecosystem: 'npm'
      name: '{{ .SourceNPMName }}'
      version: '{{ .CurrentVersion }}'
{{- template "vulnerability" .Vulnerability }}
{{- else }}
      name: '{{ .SourceNPMName }}'
{{- if .SourceNpmrcPath }}
      npmrcpath: '{{ .SourceNpmrcPath }}'
{{- end }}
{{- if .SourceURL }}
      url: '{{ .SourceURL }}'
{{- end }}
{{- if .SourceRegistryToken }}
      registrytoken: '{{ .SourceRegistryToken }}'
{{- end }}
{{- if .SourceAllowDeprecatedVersion }}
      allowdeprecatedversion: true
{{- end }}
{{- template "age" .SourceAge }}
      versionfilter:
        kind: '{{ .SourceVersionFilterKind }}'
        pattern: '{{ .SourceVersionFilterPattern }}'
{{- if or (eq .SourceVersionFilterKind "regex/semver") (eq .SourceVersionFilterKind "regex/time") }}
        regex: '{{ .SourceVersionFilterRegex }}'
{{- end }}
{{- end }}
targets:
{{- if .TargetPackageJsonEnabled }}
  {{ .TargetID }}:
    name: '{{ .TargetName }}'
    kind: 'json'
{{- if .ScmID }}
    scmid: '{{ .ScmID }}'
{{ end }}
    spec:
      file: '{{ .File }}'
      key: '{{ .TargetKey }}'
    sourceid: '{{ .SourceID }}'
{{ end }}
{{- if .TargetNPMCommand }}
  package-lock.json:
    name: '{{ .TargetName }}'
{{- if .TargetPackageJsonEnabled }}
    dependson:
      - {{ .TargetID }}
{{ end }}
    disablesourceinput: true
    kind: shell
{{- if .ScmID }}
    scmid: '{{ .ScmID }}'
{{ end }}
    spec:
      command: |-
        {{ .TargetNPMCommand }}
      changedif:
        kind: file/checksum
        spec:
          files:
            - "{{ .TargetLockFilePrefix }}package-lock.json"
            - "package.json"
      environments:
        - name: PATH
        {{- if .SourceNpmrcPath }}
        - name: NPM_CONFIG_USERCONFIG
          value: '{{ .SourceNpmrcPath }}'
        {{ end }}
      workdir: '{{ .TargetWorkdir }}'
{{- if .TargetNPMCurrentVersion }}
      currentinformation: '{{ .TargetNPMCurrentVersion }}'
{{- end }}
      newinformation: '{{ .TargetNewVersion }}'
{{ end }}
{{- if .TargetYarnCommand }}
  yarn.lock:
    name: '{{ .TargetName }}'
{{- if .TargetPackageJsonEnabled }}
    dependson:
      - {{ .TargetID }}
{{ end }}
    disablesourceinput: true
    kind: shell
{{- if .ScmID }}
    scmid: '{{ .ScmID }}'
{{ end }}
    spec:
      command: |-
        {{ .TargetYarnCommand }}
      changedif:
        kind: file/checksum
        spec:
          files:
            - "{{ .TargetLockFilePrefix }}yarn.lock"
            - "package.json"
      environments:
        - name: PATH
        {{- if .SourceNpmrcPath }}
        - name: NPM_CONFIG_USERCONFIG
          value: '{{ .SourceNpmrcPath }}'
        {{ end }}
      workdir: '{{ .TargetWorkdir }}'
{{- if .TargetYarnCurrentVersion }}
      currentinformation: '{{ .TargetYarnCurrentVersion }}'
{{- end }}
      newinformation: '{{ .TargetNewVersion }}'
{{ end }}
{{- if .TargetPnpmCommand }}
  pnpm-lock.yaml:
    name: '{{ .TargetName }}'
{{- if .TargetPackageJsonEnabled }}
    dependson:
      - {{ .TargetID }}
{{ end }}
    disablesourceinput: true
    kind: shell
{{- if .ScmID }}
    scmid: '{{ .ScmID }}'
{{ end }}
    spec:
      command: |-
        {{ .TargetPnpmCommand }}
      changedif:
        kind: file/checksum
        spec:
          files:
            - "{{ .TargetLockFilePrefix }}pnpm-lock.yaml"
            - "package.json"
      environments:
        - name: PATH
        {{- if .SourceNpmrcPath }}
        - name: NPM_CONFIG_USERCONFIG
          value: '{{ .SourceNpmrcPath }}'
        {{ end }}
      workdir: '{{ .TargetWorkdir }}'
{{- if .TargetPnpmCurrentVersion }}
      currentinformation: '{{ .TargetPnpmCurrentVersion }}'
{{- end }}
      newinformation: '{{ .TargetNewVersion }}'
{{ end }}
`
)

type manifestTemplateParams struct {
	ManifestName                 string
	SourceID                     string
	SourceName                   string
	SourceKind                   string
	SourceNPMName                string
	SourceVersionFilterKind      string
	SourceVersionFilterPattern   string
	SourceVersionFilterRegex     string
	SourceNpmrcPath              string
	SourceURL                    string
	SourceRegistryToken          string
	SourceAllowDeprecatedVersion bool
	SourceAge                    age.Spec
	// Vulnerability switches the manifest to a security update of the package, when set.
	Vulnerability *vulnerability.Spec
	// CurrentVersion is the package version checked against the OSV database by security updates.
	CurrentVersion           string
	TargetID                 string
	TargetName               string
	TargetKey                string
	TargetPackageJsonEnabled bool
	TargetWorkdir            string
	// TargetLockFilePrefix is the path from TargetWorkdir to the lock file directory, such as "../../" for a workspace project.
	TargetLockFilePrefix string
	TargetNPMCommand     string
	TargetYarnCommand    string
	TargetPnpmCommand    string
	// The current versions are the ones each lock file holds, which its target reports as
	// the version it replaces. Empty when unknown.
	TargetNPMCurrentVersion  string
	TargetYarnCurrentVersion string
	TargetPnpmCurrentVersion string
	// TargetNewVersion is the version the lock file targets report once updated.
	TargetNewVersion string
	File             string
	ScmID            string
}
