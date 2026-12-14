package compose

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v4"
)

// Problem describes one thing wrong with a compose file.
type Problem struct {
	// File is the compose file the problem was found in.
	File string
	// Path locates the problem within the file, such as "policies.0.values".
	Path string
	// Warning is set for a problem Updatecli still accepts.
	Warning bool
	// Message explains the problem.
	Message string
}

// Validate checks a compose file and every compose file it includes, without running any
// policy. Unknown keys and missing files are errors. What Updatecli still runs, such as a
// compose file without a name or an empty policy, is a warning.
//
// It returns how many compose files it checked, and an error only when the compose file
// itself cannot be read.
func Validate(filename string) ([]Problem, int, error) {

	filename = filepath.Clean(filename)

	content, err := os.ReadFile(filename)
	if err != nil {
		return nil, 0, fmt.Errorf("reading Updatecli compose file %q: %w", filename, err)
	}

	v := composeValidator{
		visited:   map[string]bool{},
		policyIDs: map[string]string{},
	}
	v.validate(filename, content, nil)

	return v.problems, len(v.visited), nil
}

// composeValidator gathers the problems of a compose file and of the files it includes.
type composeValidator struct {
	problems []Problem
	// visited holds the compose files already checked, as an included file may be
	// included more than once.
	visited map[string]bool
	// policyIDs maps each policy id to where it was first declared.
	policyIDs map[string]string
}

func (v *composeValidator) reportf(problem Problem, format string, args ...any) {
	problem.Message = fmt.Sprintf(format, args...)
	v.problems = append(v.problems, problem)
}

// validate checks one compose file. includedBy lists the files that led to it, to detect
// an include cycle.
func (v *composeValidator) validate(filename string, content []byte, includedBy []string) {

	v.visited[filename] = true
	includedBy = append(slices.Clone(includedBy), filename)

	var document interface{}
	if err := yaml.Unmarshal(content, &document); err != nil {
		v.reportf(Problem{File: filename}, "parsing compose file: %s", err)
		return
	}

	// An empty or comment only file runs nothing, which Updatecli accepts.
	if document == nil {
		return
	}

	found, err := schemaProblems(document)
	if err != nil {
		v.reportf(Problem{File: filename}, "%s", err)
	}

	// A missing required key, such as "name", is only a warning: Updatecli runs the
	// compose file without it.
	for _, problem := range found {
		v.reportf(Problem{File: filename, Path: problem.Path, Warning: problem.Missing}, "%s", problem.Message)
	}

	var spec Spec
	if err := yaml.Unmarshal(content, &spec); err != nil {
		// A value of the wrong type, which the schema usually reports already.
		if len(found) == 0 {
			v.reportf(Problem{File: filename}, "parsing compose file: %s", err)
		}

		// The included files can still be checked, if the include list itself is valid.
		var includes struct {
			Include []string `yaml:"include"`
		}
		if yaml.Unmarshal(content, &includes) == nil {
			v.validateIncludes(filename, includes.Include, includedBy)
		}
		return
	}

	v.checkFiles(filename, "env_files", spec.Env_files)
	v.checkFiles(filename, "values", spec.Values)
	v.checkFiles(filename, "secrets", spec.Secrets)

	for i, policy := range spec.Policies {
		v.validatePolicy(filename, fmt.Sprintf("policies.%d", i), policy)
	}

	v.validateIncludes(filename, spec.Include, includedBy)
}

// validatePolicy checks one policy entry of a compose file, found at path.
func (v *composeValidator) validatePolicy(filename, path string, policy Policy) {

	switch {
	case policy.IsZero():
		v.reportf(Problem{File: filename, Path: path, Warning: true},
			"empty policy, Updatecli skips it")
	case policy.Policy == "" && len(policy.Config) == 0:
		v.reportf(Problem{File: filename, Path: path, Warning: true},
			"neither %q nor %q: Updatecli runs %q or %q from the working directory",
			"policy", "config", "updatecli.yaml", "updatecli.d")
	}

	v.checkFiles(filename, path+".config", policy.Config)
	v.checkFiles(filename, path+".values", policy.Values)
	v.checkFiles(filename, path+".secrets", policy.Secrets)

	if policy.ID == "" {
		return
	}

	if first, ok := v.policyIDs[policy.ID]; ok {
		v.reportf(Problem{File: filename, Path: path + ".id", Warning: true},
			"policy id %q is already used by %s", policy.ID, first)
		return
	}

	v.policyIDs[policy.ID] = fmt.Sprintf("%s %s", filename, path)
}

// validateIncludes checks the compose files a compose file includes.
func (v *composeValidator) validateIncludes(filename string, includes []string, includedBy []string) {

	for i, include := range includes {
		path := fmt.Sprintf("include.%d", i)
		includedFile := relativePathToFile(filename, []string{include})[0]

		if slices.Contains(includedBy, includedFile) {
			v.reportf(Problem{File: filename, Path: path, Warning: true},
				"%q is already being included, Updatecli skips it", include)
			continue
		}

		if v.visited[includedFile] {
			continue
		}

		includedContent, err := os.ReadFile(includedFile)
		if err != nil {
			v.reportf(Problem{File: filename, Path: path}, "reading %q: %s", include, err)
			continue
		}

		v.validate(includedFile, includedContent, includedBy)
	}
}

// checkFiles reports the paths of a compose file that do not exist or cannot be checked. A
// path is relative to the compose file, as when Updatecli runs it.
func (v *composeValidator) checkFiles(filename, path string, paths []string) {
	for i, file := range paths {
		resolved := relativePathToFile(filename, []string{file})[0]
		_, err := os.Stat(resolved)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			v.reportf(Problem{File: filename, Path: fmt.Sprintf("%s.%d", path, i)},
				"%q does not exist", file)
		case err != nil:
			v.reportf(Problem{File: filename, Path: fmt.Sprintf("%s.%d", path, i)},
				"checking %q: %s", file, err)
		}
	}
}
