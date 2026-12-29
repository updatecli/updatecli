package file

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"github.com/updatecli/updatecli/pkg/core/log"

	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/core/text"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// skipOnNoFileFound reports a searchpattern that matched no file. Validate rejects an
// empty "file" and "files", so nothing else leaves the target without a file to update.
func (f *File) skipOnNoFileFound(resultTarget *result.Target) bool {
	if len(f.files) > 0 {
		return false
	}

	resultTarget.Description = noFileFoundMatchingCriteria
	resultTarget.Result = result.SKIPPED

	return true
}

// Target creates or updates a file from a source control management system.
// The default content is the value retrieved from source
func (f *File) Target(_ context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver, dryRun bool, resultTarget *result.Target) error {

	if err := f.initFiles(pathResolver); err != nil {
		return fmt.Errorf("init files: %w", err)
	}

	if f.skipOnNoFileFound(resultTarget) {
		return nil
	}

	var files []string

	if f.spec.Line > 0 && f.spec.ForceCreate {
		validationError := fmt.Errorf("validation error in target of type 'file': 'spec.line' and 'spec.forcecreate' are mutually exclusive")
		log.Errorln(validationError.Error())
		return validationError
	}

	// Test if target reference a file with a prefix like https:// or file://, as we don't know how to update those files.
	// We need to loop the files here before calling ReadOrForceCreate in case one of these file paths is an URL, not supported for a target
	for filePath := range f.files {
		if text.IsURL(f.files[filePath].path) {
			validationError := fmt.Errorf("validation error in target of type 'file': spec.files item value (%q) is an URL which is not supported for a target", filePath)
			log.Errorln(validationError.Error())
			return validationError
		}
	}

	// Retrieving content of file(s) in memory (nothing in case of spec.forceCreate)
	if err := f.Read(); err != nil {
		return err
	}

	originalContents := make(map[string]string)

	// Unless there is a content specified, the inputContent source value is used to fill the file
	inputContent := source
	if len(f.spec.Content) > 0 {
		inputContent = f.spec.Content
	}

	// If a template is specified, render it with the source value
	if len(f.spec.Template) > 0 {
		// Contain the template path within the working directory so a source
		// templated spec.template cannot be used to read arbitrary files. The target only
		// reads the template, so it may be a "manifest://" path shipped with a policy.
		templatePath, err := pathResolver.ResolveReadOnly(f.spec.Template)
		if err != nil {
			return fmt.Errorf("invalid template path %q: %w", f.spec.Template, err)
		}

		// Read the template from file
		templateContent, err := f.contentRetriever.ReadAll(templatePath)
		if err != nil {
			return fmt.Errorf("failed to read template file %q: %w", f.spec.Template, err)
		}

		tmpl, err := template.New("file").
			Funcs(sprig.FuncMap()).
			Parse(templateContent)
		if err != nil {
			return fmt.Errorf("failed to parse template from %q: %w", f.spec.Template, err)
		}

		templateData := map[string]interface{}{
			"source": source,
		}
		for k, v := range f.spec.TemplateData {
			if k == "source" {
				log.Warnf("TemplateData key 'source' is reserved and will be ignored")
				continue
			}
			templateData[k] = v
		}

		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, templateData); err != nil {
			return fmt.Errorf("failed to execute template from %q: %w", f.spec.Template, err)
		}
		inputContent = buf.String()
	}

	resultTarget.NewInformation = inputContent
	resultTarget.Information = "unknown"

	// If we're using a regexp for the target
	if len(f.spec.MatchPattern) > 0 {
		// use source (or spec.content) as replace pattern input if no spec.replacepattern is specified
		if len(f.spec.ReplacePattern) > 0 {
			inputContent = f.spec.ReplacePattern
		}

		// Update NewInformation to reflect what will actually be written
		resultTarget.NewInformation = inputContent

		reg, err := regexp.Compile(f.spec.MatchPattern)
		if err != nil {
			log.Errorf("Validation error in target of type 'file': Unable to parse the regexp specified at f.spec.MatchPattern (%q)", f.spec.MatchPattern)
			return err
		}

		// Extract current version from first capture group if available
		for filePath, file := range f.files {
			if matches := reg.FindStringSubmatch(file.content); len(matches) > 1 {
				resultTarget.Information = matches[1]
				log.Debugf("Extracted current version %q from capture group in file %q", matches[1], filePath)
				break // Use first match found
			}
		}

		for filePath, file := range f.files {
			// Check if there is any match in the file
			if !reg.MatchString(file.content) {
				if f.spec.SearchPattern {
					// When using both a file path pattern AND a content matching regex, then we want to ignore files that don't match the pattern
					// as otherwise we trigger error for files we don't care about.
					log.Debugf("No match found for pattern %q in file %q, removing it from the list of files to update", f.spec.MatchPattern, filePath)
					delete(f.files, filePath)
					continue
				}
				// We allow the possibility to match only some files. In that case, just a warning here
				return fmt.Errorf("no line matched in file %q for pattern %q", filePath, f.spec.MatchPattern)
			}
			log.Debugf("Match found for pattern %q in file %q", f.spec.MatchPattern, filePath)

			// Keep the original content for later comparison
			originalContents[filePath] = file.content
			file.content = reg.ReplaceAllString(file.content, inputContent)
			f.files[filePath] = file
		}

		if len(f.files) == 0 {
			return fmt.Errorf("no file found matching criteria for pattern %q", f.spec.MatchPattern)
		}

	} else {
		for filePath, file := range f.files {
			// Keep the original content for later comparison
			originalContents[filePath] = file.content
			file.content = inputContent

			f.files[filePath] = file
		}
	}

	// Nothing to do if there is no content change
	notChanged := 0
	for filePath, file := range f.files {
		if file.content == originalContents[filePath] {
			notChanged++
			log.Debugf("content from file %q already up to date", file.originalPath)
		} else {
			files = append(files, file.path)
		}
		f.files[filePath] = file
	}
	if notChanged == len(f.files) {
		resultTarget.Description = "all contents from 'file' and 'files' combined already up to date"
		resultTarget.Files = files
		resultTarget.Changed = false
		resultTarget.Result = result.SUCCESS

		return nil
	}

	sort.Strings(files)

	descriptions := []string{}

	// Otherwise write the new content to the file(s), or nothing but logs if dry run is enabled
	changedFiles := []string{}
	for filePath, file := range f.files {
		changedFiles = append(changedFiles, filePath)
		var contentType string
		var err error

		if dryRun {
			contentType = "[dry run] content"
			if f.spec.Line > 0 {
				contentType = fmt.Sprintf("[dry run] line %d", f.spec.Line)
			}
		}
		if f.spec.Line == 0 && !dryRun {
			err = f.contentRetriever.WriteToFile(file.content, file.path)
			contentType = "content"
		}
		if f.spec.Line > 0 && !dryRun {
			err = f.contentRetriever.WriteLineToFile(file.content, file.path, f.spec.Line)
			contentType = fmt.Sprintf("line %d", f.spec.Line)
		}
		if err != nil {
			return err
		}

		description := fmt.Sprintf("%q updated with %s %q",
			file.originalPath,
			contentType,
			inputContent)

		var targetDiff string
		if isBinaryContent(originalContents[filePath]) || isBinaryContent(file.content) {
			targetDiff = fmt.Sprintf("binary content differs (%d bytes original, %d bytes new)", len(originalContents[filePath]), len(file.content))
		} else {
			targetDiff = text.Diff(filePath, filePath, originalContents[filePath], file.content)
		}
		log.Infof("%s\n\n```\n%s\n```\n\n",
			description,
			targetDiff,
		)

		descriptions = append(descriptions, description)

		f.files[filePath] = file
	}

	resultTarget.Description = fmt.Sprintf("%d file(s) updated with %q:\n\t* %s\n", len(descriptions), inputContent, strings.Join(changedFiles, "\n\t* "))

	resultTarget.Result = result.ATTENTION
	resultTarget.Changed = true
	resultTarget.Files = files

	return nil
}
