package main

import (
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPrivateFilesNotServed checks the running server's /app/ file server.
// Run from the project root, against a server running from this same checkout.
// It does not reset or modify the database, or read HTTP response bodies.
func TestPrivateFilesNotServed(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("CHIRPY_TEST_URL"), "/")
	if baseURL == "" {
		t.Skip("set CHIRPY_TEST_URL to the running Chirpy server")
	}

	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") || base.Path != "" || base.RawQuery != "" || base.Fragment != "" || base.User != nil {
		t.Fatal("CHIRPY_TEST_URL must be an HTTP(S) server origin, e.g. http://localhost:8080")
	}

	if host := base.Hostname(); host != "localhost" && host != "127.0.0.1" && host != "::1" {
		t.Fatal("CHIRPY_TEST_URL must point to a local server; private filenames must not be sent to a remote host")
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host || len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}

	// Verify that the server is reachable before testing its file routes.
	resp, err := client.Get(baseURL + "/api/healthz")
	if err != nil {
		t.Fatalf("cannot reach Chirpy: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health endpoint: expected 200, got %d", resp.StatusCode)
	}

	checked, skipped := 0, 0
	assertDenied := func(requestPath string) {
		t.Helper()
		checked++
		resp, err := client.Get(baseURL + requestPath)
		if err != nil {
			t.Fatalf("GET %s: %v", requestPath, err)
		}
		resp.Body.Close() // Never print or save potentially sensitive content.
		if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusForbidden {
			t.Errorf("GET %s: expected 404 or 403, got %d", requestPath, resp.StatusCode)
		}
	}

	// Detect private files and directory listings, including hidden files and .git.
	err = filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == "." {
			return nil
		}
		if path == "static" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// A path may legitimately exist in the public directory too.
		publicPath := filepath.Join("static", path)
		if _, err := os.Stat(publicPath); err == nil {
			skipped++
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}

		// http.FileServer redirects index.html to its parent directory.
		// Private parent directories are tested separately below/above.
		if !entry.IsDir() && entry.Name() == "index.html" {
			skipped++
			return nil
		}

		// Ignore sockets, devices and other special filesystem entries.
		if !entry.IsDir() && !entry.Type().IsRegular() && entry.Type()&os.ModeSymlink == 0 {
			return nil
		}

		requestPath := "/app/" + filepath.ToSlash(path)
		if entry.IsDir() {
			requestPath += "/"
		}
		assertDenied((&url.URL{Path: requestPath}).EscapedPath())
		return nil
	})
	if err != nil {
		t.Fatalf("walk project: %v", err)
	}

	// A few additional traversal probes, using a known private source file.
	for _, path := range []string{
		"/app/%2e%2e/main.go",
		"/app/..%2fmain.go",
		"/app/%2e%2e%2fmain.go",
	} {
		assertDenied(path)
	}

	if checked <= 3 {
		t.Fatal("no private project paths were checked; run from the project root")
	}
	t.Logf("Checked %d GET requests; skipped %d public-path overlaps or index redirects", checked, skipped)
}

// TestStaticSymlinks checks that the public directory cannot expose files
// outside it through symbolic links (http.Dir follows symbolic links).
func TestStaticSymlinks(t *testing.T) {
	info, err := os.Lstat("static")
	if os.IsNotExist(err) {
		t.Fatal("static/ does not exist")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("static/ must be a real directory, not a symlink")
	}

	root, err := filepath.Abs("static")
	if err != nil {
		t.Fatal(err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink == 0 {
			return nil
		}
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Errorf("cannot resolve public symlink %s: %v", path, err)
			return nil
		}
		rel, err := filepath.Rel(root, target)
		if err != nil {
			return err
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Errorf("public symlink %s points outside static/", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
