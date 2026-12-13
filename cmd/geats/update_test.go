package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseStableVersionAndCompare(t *testing.T) {
	tests := []struct {
		value string
		valid bool
	}{
		{value: "0.8.0", valid: true},
		{value: "1.20.300", valid: true},
		{value: "v1.2.3", valid: false},
		{value: "1.2", valid: false},
		{value: "1.02.3", valid: false},
		{value: "1.2.3-beta", valid: false},
	}
	for _, test := range tests {
		_, err := parseStableVersion(test.value)
		if (err == nil) != test.valid {
			t.Errorf("parseStableVersion(%q) error = %v, valid = %t", test.value, err, test.valid)
		}
	}
	older, _ := parseStableVersion("0.8.9")
	newer, _ := parseStableVersion("0.9.0")
	if compareVersions(newer, older) != 1 || compareVersions(older, newer) != -1 || compareVersions(older, older) != 0 {
		t.Fatal("semantic version comparison is incorrect")
	}
}

func TestGeatsReleaseAssetsMatchSupportedTargets(t *testing.T) {
	tests := []struct {
		goos, goarch, asset string
		valid               bool
	}{
		{goos: "linux", goarch: "amd64", asset: "geats-linux-amd64.tar.gz", valid: true},
		{goos: "linux", goarch: "arm64", asset: "geats-linux-arm64.tar.gz", valid: true},
		{goos: "linux", goarch: "386", asset: "geats-linux-386.tar.gz", valid: true},
		{goos: "darwin", goarch: "arm64", asset: "geats-darwin-arm64.tar.gz", valid: true},
		{goos: "windows", goarch: "amd64", asset: "geats-windows-amd64.zip", valid: true},
		{goos: "windows", goarch: "386", valid: false},
		{goos: "freebsd", goarch: "amd64", valid: false},
	}
	for _, test := range tests {
		_, _, _, asset, err := geatsReleaseAsset(test.goos, test.goarch)
		if (err == nil) != test.valid || (err == nil && asset != test.asset) {
			t.Errorf("geatsReleaseAsset(%s/%s) = %q, %v", test.goos, test.goarch, asset, err)
		}
	}
}

func TestUpdateGeatsReportsLatestAndHonorsDecline(t *testing.T) {
	assetName := releaseAssetNameForHost()
	requests := 0
	server := newUpdaterTestServer(t, "v0.8.0", assetName, []byte("unused"), &requests)
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "https://")
	client := server.Client()

	var output bytes.Buffer
	if err := updateGeatsFromRelease(context.Background(), client, server.URL+"/latest", host, "0.8.0", "", nil, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "You are running the latest version of Geats (0.8.0).") || requests != 1 {
		t.Fatalf("latest result = %q; requests=%d", output.String(), requests)
	}

	output.Reset()
	if err := updateGeatsFromRelease(context.Background(), client, server.URL+"/latest", host, "0.7.0", "", strings.NewReader("no\n"), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "[y/N]") || !strings.Contains(output.String(), "Update cancelled.") || requests != 2 {
		t.Fatalf("declined update output = %q; requests=%d", output.String(), requests)
	}

	output.Reset()
	if err := updateGeatsFromRelease(context.Background(), client, server.URL+"/latest", host, "0.9.0", "", nil, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "newer than the latest GitHub release") || strings.Contains(output.String(), "[y/N]") || requests != 3 {
		t.Fatalf("newer local version result = %q; requests=%d", output.String(), requests)
	}
}

func TestUpdateGeatsDownloadsVerifiesAndReplacesBinary(t *testing.T) {
	assetName := releaseAssetNameForHost()
	binaryName := "geats"
	if runtime.GOOS == "windows" {
		binaryName = "geats.exe"
	}
	newBinary := []byte("new geats executable")
	archive := createTestTarGz(t, binaryName, newBinary)
	requests := 0
	server := newUpdaterTestServer(t, "v0.9.0", assetName, archive, &requests)
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "https://")
	executable := filepath.Join(t.TempDir(), binaryName)
	if err := os.WriteFile(executable, []byte("old geats executable"), 0700); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	err := updateGeatsFromRelease(
		context.Background(), server.Client(), server.URL+"/latest", host,
		"0.8.0", executable, strings.NewReader("YES\n"), &output,
	)
	if err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installed, newBinary) {
		t.Fatalf("installed binary = %q, want %q", installed, newBinary)
	}
	if !strings.Contains(output.String(), "Successfully updated Geats to v0.9.0") || requests != 3 {
		t.Fatalf("update output = %q; requests=%d", output.String(), requests)
	}
}

func TestUpdateGeatsRejectsChecksumMismatchWithoutReplacingBinary(t *testing.T) {
	assetName := releaseAssetNameForHost()
	archive := createTestTarGz(t, "geats", []byte("new executable"))
	requests := 0
	server := newUpdaterTestServer(t, "v0.9.0", assetName, archive, &requests)
	defer server.Close()
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			writeTestRelease(t, w, "v0.9.0", assetName, server.URL+"/download/"+assetName)
		case "/download/SHA256SUMS":
			fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", sha256.Size*2), assetName)
		case "/download/" + assetName:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	})
	host := strings.TrimPrefix(server.URL, "https://")
	executable := filepath.Join(t.TempDir(), "geats")
	original := []byte("old executable")
	if err := os.WriteFile(executable, original, 0700); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	err := updateGeatsFromRelease(
		context.Background(), server.Client(), server.URL+"/latest", host,
		"0.8.0", executable, strings.NewReader("y\n"), &output,
	)
	if err == nil || !strings.Contains(err.Error(), "SHA-256 verification failed") {
		t.Fatalf("update error = %v, want checksum failure", err)
	}
	installed, readErr := os.ReadFile(executable)
	if readErr != nil || !bytes.Equal(installed, original) {
		t.Fatalf("failed update changed executable: %q, %v", installed, readErr)
	}
}

func TestExtractReleaseBinaryFromWindowsZip(t *testing.T) {
	binary := []byte("windows executable")
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	file, err := writer.Create("geats.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := extractReleaseBinary(archive.Bytes(), "geats-windows-amd64.zip", "geats.exe")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, binary) {
		t.Fatalf("extracted binary = %q, want %q", got, binary)
	}
}

func TestValidateReleaseAssetURL(t *testing.T) {
	for _, test := range []struct {
		url  string
		host string
		ok   bool
	}{
		{url: "https://github.com/reyhanaarch64/geats-lang/releases/download/v1/geats.zip", host: "github.com", ok: true},
		{url: "http://github.com/file", host: "github.com"},
		{url: "https://evil.example/file", host: "github.com"},
		{url: "https://user@github.com/file", host: "github.com"},
		{url: "https://github.com:443/file", host: "github.com"},
	} {
		err := validateReleaseAssetURL(test.url, test.host)
		if (err == nil) != test.ok {
			t.Errorf("validateReleaseAssetURL(%q) error = %v, want ok=%t", test.url, err, test.ok)
		}
	}
}

func TestUpdateCommandRejectsExtraArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-u", "extra"}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "-u does not accept additional arguments") {
		t.Fatalf("run(-u extra) = (%d, %q), want usage error", code, stderr.String())
	}
}

func releaseAssetNameForHost() string {
	_, _, _, asset, err := geatsReleaseAsset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		panic(err)
	}
	return asset
}

func newUpdaterTestServer(t *testing.T, tag, assetName string, archive []byte, requests *int) *httptest.Server {
	t.Helper()
	checksum := sha256.Sum256(archive)
	checksumLine := fmt.Sprintf("%s  %s\n", hex.EncodeToString(checksum[:]), assetName)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests++
		switch r.URL.Path {
		case "/latest":
			writeTestRelease(t, w, tag, assetName, "https://"+r.Host+"/download/"+assetName)
		case "/download/SHA256SUMS":
			_, _ = io.WriteString(w, checksumLine)
		case "/download/" + assetName:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	return server
}

func writeTestRelease(t *testing.T, w http.ResponseWriter, tag, assetName, downloadURL string) {
	t.Helper()
	release := map[string]interface{}{
		"tag_name": tag,
		"assets": []map[string]string{{
			"name":                 assetName,
			"browser_download_url": downloadURL,
		}},
	}
	if err := json.NewEncoder(w).Encode(release); err != nil {
		t.Errorf("encode test release: %v", err)
	}
}

func createTestTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var archive bytes.Buffer
	gzipWriter := gzip.NewWriter(&archive)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0700, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}
