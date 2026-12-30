package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/sgaunet/mdtohtml/pkg/validator"
)

// Recognised report formats of the validate command.
const (
	formatText = "text"
	formatJSON = "json"
)

// errUnknownReportFormat is returned when --format of the validate command is set
// to an unrecognised value.
var errUnknownReportFormat = errors.New("unknown --format value (expected text or json)")

// validationReport is the result of the validate command. Its JSON form is
// documented in the README.
type validationReport struct {
	Files []fileReport `json:"files"`
}

type fileReport struct {
	Path string `json:"path"`
	// Error tells why the file could not be checked.
	Error    string              `json:"error,omitempty"`
	Problems []validator.Problem `json:"problems"`
}

// resolveReportFormat returns the function writing reports in the given format.
func resolveReportFormat(format string) (func(io.Writer, validationReport) error, error) {
	switch strings.ToLower(format) {
	case formatText:
		return writeTextReport, nil
	case formatJSON:
		return writeJSONReport, nil
	default:
		return nil, fmt.Errorf("%w: %s", errUnknownReportFormat, format)
	}
}

// writeTextReport writes one line for each problem, then the state of the file.
// The files that could not be checked are left out: Cobra prints their error.
func writeTextReport(w io.Writer, report validationReport) error {
	var out strings.Builder
	for _, file := range report.Files {
		for _, p := range file.Problems {
			fmt.Fprintf(&out, "%s:%d:%d: %s (%s)\n", file.Path, p.Line, p.Column, p.Message, p.Rule)
		}
		switch {
		case file.Error != "":
		case len(file.Problems) > 0:
			fmt.Fprintf(&out, "⚠ %s has %s\n", file.Path, plural(len(file.Problems), "problem"))
		default:
			fmt.Fprintf(&out, "✓ %s is valid Markdown\n", file.Path)
		}
	}
	_, err := io.WriteString(w, out.String())
	return err //nolint:wrapcheck // wrapped by the caller
}

func writeJSONReport(w io.Writer, report validationReport) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report) //nolint:wrapcheck // wrapped by the caller
}

// plural returns a count followed by a noun, such as "1 file" or "2 files".
func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
