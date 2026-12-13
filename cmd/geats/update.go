package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	githubLatestReleaseURL = "https://api.github.com/repos/reyhanaarch64/geats-lang/releases/latest"
	maxReleaseMetadataSize = 2 << 20
	maxChecksumFileSize    = 1 << 20
	maxReleaseAssetSize    = 128 << 20
	maxGeatsBinarySize     = 100 << 20
)

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func updateGeats(input io.Reader, stdout io.Writer) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot locate the current executable: %w", err)
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return fmt.Errorf("cannot resolve the current executable path: %w", err)
	}
	return updateGeatsFromRelease(
		context.Background(),
		&http.Client{
			Timeout: 45 * time.Second,
			CheckRedirect: func(request *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return fmt.Errorf("too many redirects")
				}
				switch request.URL.Hostname() {
				case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
					if request.URL.Scheme != "https" {
						return fmt.Errorf("refusing insecure redirect")
					}
					return nil
				default:
					return fmt.Errorf("refusing redirect to untrusted host %q", request.URL.Hostname())
				}
			},
		},
		githubLatestReleaseURL,
		"github.com",
		version,
		executable,
		input,
		stdout,
	)
}

func updateGeatsFromRelease(
	ctx context.Context,
	client *http.Client,
	releaseURL, downloadHost, currentVersion, executable string,
	input io.Reader,
	stdout io.Writer,
) error {
	if client == nil {
		return fmt.Errorf("HTTP client is not configured")
	}
	current, err := parseStableVersion(currentVersion)
	if err != nil {
		return fmt.Errorf("cannot determine the installed Geats version: %w", err)
	}
	fmt.Fprintln(stdout, "Checking GitHub for the latest Geats release...")
	release, err := fetchLatestRelease(ctx, client, releaseURL)
	if err != nil {
		return err
	}
	latest, err := parseStableVersion(strings.TrimPrefix(release.TagName, "v"))
	if err != nil {
		return fmt.Errorf("GitHub returned an invalid release tag %q", release.TagName)
	}
	switch compareVersions(latest, current) {
	case 0:
		fmt.Fprintf(stdout, "You are running the latest version of Geats (%s).\n", currentVersion)
		return nil
	case -1:
		fmt.Fprintf(stdout, "You are running Geats %s, which is newer than the latest GitHub release (%s).\n", currentVersion, release.TagName)
		return nil
	}
	fmt.Fprintf(stdout, "A new Geats version is available: %s (current: %s).\n", release.TagName, currentVersion)
	fmt.Fprint(stdout, "Would you like to update now? [y/N] ")
	answer, err := readUpdateConfirmation(input)
	if err != nil {
		return fmt.Errorf("cannot read update confirmation: %w", err)
	}
	if answer != "y" && answer != "yes" {
		fmt.Fprintln(stdout, "Update cancelled.")
		return nil
	}

	platform, architecture, binaryName, assetName, err := geatsReleaseAsset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	assetURL := ""
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			assetURL = asset.BrowserDownloadURL
			break
		}
	}
	if assetURL == "" {
		return fmt.Errorf("GitHub release %s does not include %s", release.TagName, assetName)
	}
	if err := validateReleaseAssetURL(assetURL, downloadHost); err != nil {
		return err
	}

	checksumsURL := strings.TrimSuffix(assetURL, assetName) + "SHA256SUMS"
	checksumBytes, err := fetchBounded(ctx, client, checksumsURL, maxChecksumFileSize)
	if err != nil {
		return fmt.Errorf("cannot download release checksums: %w", err)
	}
	expectedChecksum, err := releaseChecksum(checksumBytes, assetName)
	if err != nil {
		return err
	}
	archive, err := fetchBounded(ctx, client, assetURL, maxReleaseAssetSize)
	if err != nil {
		return fmt.Errorf("cannot download %s: %w", assetName, err)
	}
	actualChecksum := sha256.Sum256(archive)
	if !strings.EqualFold(expectedChecksum, hex.EncodeToString(actualChecksum[:])) {
		return fmt.Errorf("SHA-256 verification failed for %s", assetName)
	}
	binary, err := extractReleaseBinary(archive, assetName, binaryName)
	if err != nil {
		return err
	}
	if len(binary) == 0 || len(binary) > maxGeatsBinarySize {
		return fmt.Errorf("release binary size is invalid")
	}
	if err := installUpdatedBinary(executable, binary); err != nil {
		manualPath, saveErr := saveUpdateForManualInstall(binary, binaryName)
		if saveErr != nil {
			return fmt.Errorf("cannot replace %s: %v; cannot save the update for manual installation: %w", executable, err, saveErr)
		}
		return fmt.Errorf("cannot replace %s: %v; the verified update was saved to %s. Replace the executable manually to finish updating", executable, err, manualPath)
	}
	fmt.Fprintf(stdout, "Successfully updated Geats to %s for %s/%s.\n", release.TagName, platform, architecture)
	return nil
}

func readUpdateConfirmation(input io.Reader) (string, error) {
	if input == nil {
		return "", fmt.Errorf("stdin is unavailable")
	}
	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	if len(line) > 4096 {
		return "", fmt.Errorf("confirmation input is too long")
	}
	return strings.ToLower(strings.TrimSpace(string(line))), nil
}

type semanticVersion struct {
	major int
	minor int
	patch int
}

func parseStableVersion(value string) (semanticVersion, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return semanticVersion{}, fmt.Errorf("expected a stable semantic version in major.minor.patch format")
	}
	numbers := [3]int{}
	for index, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return semanticVersion{}, fmt.Errorf("invalid semantic version %q", value)
		}
		for _, character := range part {
			if character < '0' || character > '9' {
				return semanticVersion{}, fmt.Errorf("invalid semantic version %q", value)
			}
		}
		number, err := strconv.Atoi(part)
		if err != nil {
			return semanticVersion{}, fmt.Errorf("invalid semantic version %q", value)
		}
		numbers[index] = number
	}
	return semanticVersion{major: numbers[0], minor: numbers[1], patch: numbers[2]}, nil
}

func compareVersions(left, right semanticVersion) int {
	leftValues := [...]int{left.major, left.minor, left.patch}
	rightValues := [...]int{right.major, right.minor, right.patch}
	for index := range leftValues {
		if leftValues[index] > rightValues[index] {
			return 1
		}
		if leftValues[index] < rightValues[index] {
			return -1
		}
	}
	return 0
}

func fetchLatestRelease(ctx context.Context, client *http.Client, endpoint string) (githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return githubRelease{}, fmt.Errorf("cannot create GitHub release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "geats/"+version)
	response, err := client.Do(req)
	if err != nil {
		return githubRelease{}, fmt.Errorf("cannot check GitHub releases: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return githubRelease{}, fmt.Errorf("GitHub release check failed with HTTP status %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxReleaseMetadataSize+1))
	if err != nil {
		return githubRelease{}, fmt.Errorf("cannot read GitHub release metadata: %w", err)
	}
	if len(data) > maxReleaseMetadataSize {
		return githubRelease{}, fmt.Errorf("GitHub release metadata exceeds the size limit")
	}
	var release githubRelease
	if err := json.Unmarshal(data, &release); err != nil {
		return githubRelease{}, fmt.Errorf("cannot parse GitHub release metadata: %w", err)
	}
	if release.TagName == "" {
		return githubRelease{}, fmt.Errorf("GitHub returned release metadata without a tag")
	}
	return release, nil
}

func geatsReleaseAsset(goos, goarch string) (platform, architecture, binaryName, assetName string, err error) {
	if goos != "linux" && goos != "darwin" && goos != "windows" {
		return "", "", "", "", fmt.Errorf("automatic updates are not supported on %s/%s; download a release manually from https://github.com/reyhanaarch64/geats-lang/releases", goos, goarch)
	}
	switch goarch {
	case "amd64", "arm64":
	case "386":
		if goos != "linux" {
			return "", "", "", "", fmt.Errorf("automatic updates are not supported on %s/386; download a release manually from https://github.com/reyhanaarch64/geats-lang/releases", goos)
		}
	default:
		return "", "", "", "", fmt.Errorf("automatic updates are not supported on %s/%s; download a release manually from https://github.com/reyhanaarch64/geats-lang/releases", goos, goarch)
	}
	platform, architecture = goos, goarch
	binaryName = "geats"
	extension := ".tar.gz"
	if goos == "windows" {
		binaryName = "geats.exe"
		extension = ".zip"
	}
	assetName = fmt.Sprintf("geats-%s-%s%s", platform, architecture, extension)
	return platform, architecture, binaryName, assetName, nil
}

func validateReleaseAssetURL(rawURL, expectedHost string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != expectedHost ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("GitHub returned an unsafe release asset URL")
	}
	return nil
}

func fetchBounded(ctx context.Context, client *http.Client, endpoint string, maximum int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "geats/"+version)
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maximum+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maximum {
		return nil, fmt.Errorf("response exceeds the %d-byte size limit", maximum)
	}
	return data, nil
}

func releaseChecksum(data []byte, assetName string) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == assetName {
			if len(fields[0]) != sha256.Size*2 {
				return "", fmt.Errorf("invalid SHA-256 checksum for %s", assetName)
			}
			if _, err := hex.DecodeString(fields[0]); err != nil {
				return "", fmt.Errorf("invalid SHA-256 checksum for %s", assetName)
			}
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS does not contain a checksum for %s", assetName)
}

func extractReleaseBinary(archive []byte, assetName, binaryName string) ([]byte, error) {
	switch {
	case strings.HasSuffix(assetName, ".zip"):
		reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("cannot open release ZIP archive: %w", err)
		}
		for _, file := range reader.File {
			if file.Name != binaryName {
				continue
			}
			if file.FileInfo().IsDir() || file.UncompressedSize64 > maxGeatsBinarySize {
				return nil, fmt.Errorf("release ZIP contains an invalid binary")
			}
			stream, err := file.Open()
			if err != nil {
				return nil, fmt.Errorf("cannot open binary in release ZIP: %w", err)
			}
			binary, readErr := io.ReadAll(io.LimitReader(stream, maxGeatsBinarySize+1))
			closeErr := stream.Close()
			if readErr != nil {
				return nil, fmt.Errorf("cannot extract binary from release ZIP: %w", readErr)
			}
			if closeErr != nil {
				return nil, fmt.Errorf("cannot close binary in release ZIP: %w", closeErr)
			}
			if int64(len(binary)) > maxGeatsBinarySize {
				return nil, fmt.Errorf("release binary exceeds the size limit")
			}
			return binary, nil
		}
	case strings.HasSuffix(assetName, ".tar.gz"):
		compressed := bytes.NewReader(archive)
		gzipReader, err := gzip.NewReader(compressed)
		if err != nil {
			return nil, fmt.Errorf("cannot open release tar.gz archive: %w", err)
		}
		defer gzipReader.Close()
		tarReader := tar.NewReader(gzipReader)
		for {
			header, err := tarReader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("cannot read release tar.gz archive: %w", err)
			}
			if header.Name != binaryName {
				continue
			}
			if header.Typeflag != tar.TypeReg || header.Size < 0 || header.Size > maxGeatsBinarySize {
				return nil, fmt.Errorf("release tar.gz contains an invalid binary")
			}
			binary, err := io.ReadAll(io.LimitReader(tarReader, maxGeatsBinarySize+1))
			if err != nil {
				return nil, fmt.Errorf("cannot extract binary from release tar.gz: %w", err)
			}
			if int64(len(binary)) != header.Size {
				return nil, fmt.Errorf("release binary has an invalid size")
			}
			return binary, nil
		}
	default:
		return nil, fmt.Errorf("unsupported release archive %s", assetName)
	}
	return nil, fmt.Errorf("release archive does not contain %s", binaryName)
}

func installUpdatedBinary(executable string, binary []byte) error {
	info, err := os.Stat(executable)
	if err != nil {
		return fmt.Errorf("cannot access current executable: %w", err)
	}
	mode := info.Mode().Perm()
	if runtime.GOOS == "windows" {
		mode = 0700
	}
	directory := filepath.Dir(executable)
	staged, err := os.CreateTemp(directory, ".geats-update-*")
	if err != nil {
		return fmt.Errorf("cannot stage update beside current executable: %w", err)
	}
	stagedPath := staged.Name()
	defer os.Remove(stagedPath)
	if err := staged.Chmod(mode); err != nil {
		_ = staged.Close()
		return fmt.Errorf("cannot set updated executable permissions: %w", err)
	}
	if _, err := staged.Write(binary); err != nil {
		_ = staged.Close()
		return fmt.Errorf("cannot write updated executable: %w", err)
	}
	if err := staged.Sync(); err != nil {
		_ = staged.Close()
		return fmt.Errorf("cannot sync updated executable: %w", err)
	}
	if err := staged.Close(); err != nil {
		return fmt.Errorf("cannot close updated executable: %w", err)
	}
	if err := os.Rename(stagedPath, executable); err != nil {
		return fmt.Errorf("cannot atomically replace current executable: %w", err)
	}
	return nil
}

func saveUpdateForManualInstall(binary []byte, binaryName string) (string, error) {
	file, err := os.CreateTemp("", "geats-update-*"+filepath.Ext(binaryName))
	if err != nil {
		return "", err
	}
	path := file.Name()
	if err := file.Chmod(0700); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if _, err := file.Write(binary); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
