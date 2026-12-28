package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateInputFile(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a valid file
	validFile := filepath.Join(tmpDir, "test.md")
	if err := os.WriteFile(validFile, []byte("# Test"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{
			name: "valid file",
			path: validFile,
		},
		{
			name:    "nonexistent file",
			path:    filepath.Join(tmpDir, "nonexistent.md"),
			wantErr: errFileNotFound,
		},
		{
			name:    "directory instead of file",
			path:    tmpDir,
			wantErr: errNotAFile,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateInputFile(tt.path)
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("validateInputFile() unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Errorf("validateInputFile() expected error wrapping %v, got nil", tt.wantErr)
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("validateInputFile() error = %v, want wrapping %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateInputDir(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a regular file
	regularFile := filepath.Join(tmpDir, "file.txt")
	if err := os.WriteFile(regularFile, []byte("content"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{
			name: "valid directory",
			path: tmpDir,
		},
		{
			name:    "nonexistent directory",
			path:    filepath.Join(tmpDir, "nonexistent"),
			wantErr: errDirNotFound,
		},
		{
			name:    "file instead of directory",
			path:    regularFile,
			wantErr: errNotADir,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateInputDir(tt.path)
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("validateInputDir() unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Errorf("validateInputDir() expected error wrapping %v, got nil", tt.wantErr)
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("validateInputDir() error = %v, want wrapping %v", err, tt.wantErr)
			}
		})
	}
}

// TestValidateInputStatErrors covers the paths that exist in part, or that
// cannot be looked up, for both input validators.
func TestValidateInputStatErrors(t *testing.T) {
	validators := []struct {
		name     string
		validate func(string) error
		wantMsg  string
	}{
		{"file", validateInputFile, "cannot access input file"},
		{"dir", validateInputDir, "cannot access input directory"},
	}

	for _, v := range validators {
		t.Run(v.name+"/permission denied", func(t *testing.T) {
			skipIfRoot(t)
			locked := filepath.Join(t.TempDir(), "locked")
			if err := os.Mkdir(locked, 0); err != nil {
				t.Fatal(err)
			}
			if err := v.validate(filepath.Join(locked, "entry")); !errors.Is(err, errPermissionDenied) {
				t.Errorf("error = %v, want wrapping %v", err, errPermissionDenied)
			}
		})

		t.Run(v.name+"/path below a regular file", func(t *testing.T) {
			file := writeFile(t, filepath.Join(t.TempDir(), "file.md"), "# Test")
			err := v.validate(filepath.Join(file, "entry"))
			if err == nil || !strings.Contains(err.Error(), v.wantMsg) {
				t.Errorf("error = %v, want it to contain %q", err, v.wantMsg)
			}
		})
	}
}

func TestResolveFormat(t *testing.T) {
	tests := []struct {
		name     string
		explicit string
		output   string
		want     string
		wantErr  error
	}{
		{name: "explicit html", explicit: "html", output: "out.pdf", want: formatHTML},
		{name: "explicit pdf", explicit: "pdf", output: "out.html", want: formatPDF},
		{name: "explicit mixed case", explicit: "PdF", want: formatPDF},
		{name: "inferred pdf", output: "out.pdf", want: formatPDF},
		{name: "inferred pdf, uppercase extension", output: "OUT.PDF", want: formatPDF},
		{name: "inferred html", output: "out.html", want: formatHTML},
		{name: "other extension falls back to html", output: "out.txt", want: formatHTML},
		{name: "no extension falls back to html", output: "out", want: formatHTML},
		{name: "nothing set", want: formatHTML},
		{name: "unknown format", explicit: "docx", output: "out.html", wantErr: errUnknownFormat},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveFormat(tt.explicit, tt.output)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("resolveFormat() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFetchCSSURLTruncatedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Announce more than is sent: the client fails while reading the body.
		w.Header().Set("Content-Length", "100")
		fmt.Fprint(w, "body {")
	}))
	defer srv.Close()

	if css, err := fetchCSSURL(srv.URL); !errors.Is(err, errCSSFetchFailed) {
		t.Errorf("fetchCSSURL() = %q, %v, want error wrapping %v", css, err, errCSSFetchFailed)
	}
}

// TestFetchCSSURLTimeout checks that a server that stops answering does not
// hang the CLI, whether or not it has started to send the CSS.
func TestFetchCSSURLTimeout(t *testing.T) {
	preserve(t, &cssFetchTimeout)
	cssFetchTimeout = 100 * time.Millisecond

	for _, tt := range []struct {
		name, sent string
	}{
		{name: "no answer"},
		{name: "incomplete body", sent: "body {"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.sent != "" {
					fmt.Fprint(w, tt.sent)
					w.(http.Flusher).Flush()
				}
				// Without a timeout, the request succeeds after a while: the
				// test fails instead of hanging.
				select {
				case <-r.Context().Done():
				case <-time.After(2 * time.Second):
				}
			}))
			defer srv.Close()

			css, err := fetchCSSURL(srv.URL)
			if !errors.Is(err, errCSSFetchFailed) || !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("fetchCSSURL() = %q, %v, want error wrapping %v and %v",
					css, err, errCSSFetchFailed, context.DeadlineExceeded)
			}
		})
	}
}

// TestReadCSSFileErrors checks that only a missing file is reported as such.
func TestReadCSSFileErrors(t *testing.T) {
	check := func(t *testing.T, path string, wantNotFound bool, wantMsg string) {
		t.Helper()
		css, err := readCSSFile(path)
		if err == nil {
			t.Fatalf("readCSSFile() = %q, want an error", css)
		}
		if got := errors.Is(err, errCSSFileNotFound); got != wantNotFound {
			t.Errorf("error = %v, wraps %q: %t, want %t", err, errCSSFileNotFound, got, wantNotFound)
		}
		for _, s := range []string{wantMsg, path} {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("error = %q, want it to contain %q", err, s)
			}
		}
	}

	t.Run("missing file", func(t *testing.T) {
		check(t, filepath.Join(t.TempDir(), "missing.css"), true, "CSS file not found")
	})

	t.Run("directory", func(t *testing.T) {
		check(t, t.TempDir(), false, "cannot read CSS file")
	})

	t.Run("unreadable file", func(t *testing.T) {
		skipIfRoot(t)
		path := writeFile(t, filepath.Join(t.TempDir(), "unreadable.css"), baseCSS)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		check(t, path, false, "permission denied")
	})
}

func TestResolveCSSOptions(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a CSS file for testing
	cssFile := filepath.Join(tmpDir, "custom.css")
	if err := os.WriteFile(cssFile, []byte("body { color: red; }"), 0644); err != nil {
		t.Fatalf("Failed to create CSS file: %v", err)
	}

	additionalFile := filepath.Join(tmpDir, "extra.css")
	if err := os.WriteFile(additionalFile, []byte("p { margin: 0; }"), 0644); err != nil {
		t.Fatalf("Failed to create additional CSS file: %v", err)
	}

	// HTTP test server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/style.css" {
			fmt.Fprint(w, "h1 { font-size: 2em; }")
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	tests := []struct {
		name              string
		cssFile           string
		cssURL            string
		additionalCSSFile string
		noCSS             bool
		wantSource        string
		wantAdditional    string
		wantErr           error
	}{
		{
			name: "no flags",
		},
		{
			name:       "cssFile set",
			cssFile:    cssFile,
			wantSource: "body { color: red; }",
		},
		{
			name:       "cssURL set",
			cssURL:     srv.URL + "/style.css",
			wantSource: "h1 { font-size: 2em; }",
		},
		{
			name:              "additionalCSSFile set",
			additionalCSSFile: additionalFile,
			wantAdditional:    "p { margin: 0; }",
		},
		{
			name:    "noCSS + cssFile conflict",
			noCSS:   true,
			cssFile: cssFile,
			wantErr: errConflictingCSS,
		},
		{
			name:    "noCSS + cssURL conflict",
			noCSS:   true,
			cssURL:  srv.URL + "/style.css",
			wantErr: errConflictingCSS,
		},
		{
			name:    "cssFile + cssURL conflict",
			cssFile: cssFile,
			cssURL:  srv.URL + "/style.css",
			wantErr: errBothCSSSourcesProvided,
		},
		{
			name:              "noCSS + additionalCSS silently returns empty",
			noCSS:             true,
			additionalCSSFile: additionalFile,
		},
		{
			name:    "nonexistent file",
			cssFile: filepath.Join(tmpDir, "nonexistent.css"),
			wantErr: errCSSFileNotFound,
		},
		{
			name:    "URL returns 404",
			cssURL:  srv.URL + "/notfound.css",
			wantErr: errCSSFetchFailed,
		},
		{
			name:    "URL unreachable",
			cssURL:  "http://127.0.0.1:1/unreachable.css",
			wantErr: errCSSFetchFailed,
		},
		{
			name:              "cssFile + additionalCSS both populated",
			cssFile:           cssFile,
			additionalCSSFile: additionalFile,
			wantSource:        "body { color: red; }",
			wantAdditional:    "p { margin: 0; }",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, additional, err := resolveCSSOptions(tt.cssFile, tt.cssURL, tt.additionalCSSFile, tt.noCSS)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error wrapping %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want wrapping %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if source != tt.wantSource {
				t.Errorf("cssSource = %q, want %q", source, tt.wantSource)
			}
			if additional != tt.wantAdditional {
				t.Errorf("additionalCSS = %q, want %q", additional, tt.wantAdditional)
			}
		})
	}
}
