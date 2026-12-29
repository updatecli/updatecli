package result

import (
	"bytes"
)

// Source holds source execution result
type Source struct {
	// Name holds the source name
	Name string
	/*
		Result holds the source result, accepted values must be one:
			* "SUCCESS"
			* "FAILURE"
			* "ATTENTION"
			* "SKIPPED"
	*/
	Result string
	// Information stores the information detected by the source execution such as a version,
	// as the plugin returned it, before transformers.
	Information string
	// TransformedInformation stores the value the source hands to conditions and targets:
	// Information after the source transformers, or Information itself without any.
	// It is empty when the source or its transformers failed.
	TransformedInformation string
	// Purl stores the package URL identifying the package the source queries, without
	// version: the version is Information. It is set by the manifest "purl" setting, or
	// else by the plugin when it knows the package, and is empty otherwise.
	// Sources of different kinds or parameters following the same dependency share it.
	Purl string
	// Description stores the source execution description
	Description string
	// Scm stores scm information
	Scm SCM
	// ID contains a uniq identifier for the source
	ID string
	// ConsoleOutput stores the console output of the source execution.
	// It may include lines from resources running at the same time.
	ConsoleOutput string
	// Config stores the source configuration
	Config any
}

// SetConsoleOutput sets the console output of the source execution
func (s *Source) SetConsoleOutput(out *bytes.Buffer) {
	s.ConsoleOutput = out.String()
}
