package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	gitmemory "github.com/go-git/go-git/v5/storage/memory"
	"golang.org/x/crypto/ssh/agent"
	"gopkg.in/yaml.v3"
)

const (
	moduleConfigFile    = "modules.yaml"
	moduleLockFile      = "modules.lock.yaml"
	legacyModuleConfig  = "module.yaml"
	legacyModuleLock    = "module.lock.yaml"
	packageManifestFile = "manifest.yaml"
	legacyManifestFile  = "manifest.toml"
	maxPackageFiles     = 100_000
	maxPackageBytes     = 128 << 20
	maxConfigBytes      = 1 << 20
	gitOperationTimeout = 2 * time.Minute
)

var fullCommitHash = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
var fullSHA256Hash = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

type projectModuleConfig struct {
	Dependencies map[string]GitDependency `yaml:"dependencies"`
}

func (s *projectResolverState) ensureCacheParent(name string) (string, error) {
	if err := os.MkdirAll(s.modulesDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create .geats_modules: %w", err)
	}
	modulesInfo, err := os.Lstat(s.modulesDir)
	if err != nil {
		return "", err
	}
	if modulesInfo.Mode()&os.ModeSymlink != 0 || !modulesInfo.IsDir() {
		return "", fmt.Errorf(".geats_modules must be a real directory, not a symlink")
	}
	if err := os.MkdirAll(s.cacheDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create dependency cache: %w", err)
	}
	cacheInfo, err := os.Lstat(s.cacheDir)
	if err != nil {
		return "", err
	}
	if cacheInfo.Mode()&os.ModeSymlink != 0 || !cacheInfo.IsDir() {
		return "", fmt.Errorf("dependency cache path must be a real directory, not a symlink")
	}
	cacheRoot, err := filepath.EvalSymlinks(s.cacheDir)
	if err != nil {
		return "", err
	}
	modulesRoot, err := filepath.EvalSymlinks(s.modulesDir)
	if err != nil {
		return "", err
	}
	if err := ensurePathWithin(modulesRoot, cacheRoot); err != nil {
		return "", fmt.Errorf("dependency cache escapes .geats_modules")
	}
	cacheParent := filepath.Join(cacheRoot, filepath.FromSlash(name))
	if err := os.MkdirAll(cacheParent, 0700); err != nil {
		return "", fmt.Errorf("failed to create dependency cache directory: %w", err)
	}
	cacheParent, err = filepath.EvalSymlinks(cacheParent)
	if err != nil {
		return "", err
	}
	if err := ensurePathWithin(cacheRoot, cacheParent); err != nil {
		return "", fmt.Errorf("dependency cache path for %q escapes the cache directory", name)
	}
	return cacheParent, nil
}

type GitDependency struct {
	Git    string `yaml:"git"`
	Ref    string `yaml:"ref"`
	Subdir string `yaml:"subdir,omitempty"`
}

type moduleLock struct {
	Version      int                      `yaml:"version"`
	Dependencies map[string]lockedPackage `yaml:"dependencies"`
}

type lockedPackage struct {
	Git     string `yaml:"git"`
	Ref     string `yaml:"ref"`
	Subdir  string `yaml:"subdir,omitempty"`
	Commit  string `yaml:"commit"`
	SHA256  string `yaml:"sha256"`
	Version string `yaml:"version,omitempty"`
}

type resolvedPackage struct {
	Dependency GitDependency
	Lock       lockedPackage
	Root       string
	Entry      string
}

type projectResolverState struct {
	root         string
	modulesDir   string
	cacheDir     string
	rootConfig   projectModuleConfig
	originalLock moduleLock
	lockPath     string
	resolved     map[string]resolvedPackage
	packageRoots map[string]string
	currentLock  map[string]lockedPackage
	initialized  bool
}

func newProjectResolverState(root string) (*projectResolverState, error) {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve project root: %w", err)
	}
	return &projectResolverState{
		root:         absoluteRoot,
		modulesDir:   filepath.Join(absoluteRoot, ".geats_modules"),
		cacheDir:     filepath.Join(absoluteRoot, ".geats_modules", ".cache"),
		lockPath:     filepath.Join(absoluteRoot, moduleLockFile),
		resolved:     make(map[string]resolvedPackage),
		packageRoots: make(map[string]string),
		currentLock:  make(map[string]lockedPackage),
	}, nil
}

// NewProjectModuleResolver creates a resolver for local and declared Git dependencies.
func NewProjectModuleResolver(root string) (ProjectModuleResolver, error) {
	state, err := newProjectResolverState(root)
	if err != nil {
		return ProjectModuleResolver{}, err
	}
	if err := state.initialize(); err != nil {
		return ProjectModuleResolver{}, err
	}
	return ProjectModuleResolver{RootDir: state.root, state: state}, nil
}

func (s *projectResolverState) initialize() error {
	if s.initialized {
		return nil
	}
	config, err := readProjectModuleConfig(filepath.Join(s.root, moduleConfigFile))
	if err != nil {
		return err
	}
	lock, err := readModuleLock(s.lockPath)
	if err != nil {
		return err
	}
	s.rootConfig = config
	s.originalLock = lock
	for name, dependency := range lock.Dependencies {
		s.currentLock[name] = dependency
	}
	s.initialized = true
	return nil
}

func readProjectModuleConfig(path string) (projectModuleConfig, error) {
	if err := rejectLegacyFile(path, legacyModuleConfig, moduleConfigFile); err != nil {
		return projectModuleConfig{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return projectModuleConfig{Dependencies: map[string]GitDependency{}}, nil
	}
	if err != nil {
		return projectModuleConfig{}, fmt.Errorf("failed to read %s: %w", moduleConfigFile, err)
	}
	if len(data) > maxConfigBytes {
		return projectModuleConfig{}, fmt.Errorf("%s exceeds the %d-byte limit", moduleConfigFile, maxConfigBytes)
	}
	var config projectModuleConfig
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return projectModuleConfig{}, fmt.Errorf("invalid %s: %w", moduleConfigFile, err)
	}
	if err := ensureSingleYAMLDocument(decoder); err != nil {
		return projectModuleConfig{}, fmt.Errorf("invalid %s: %w", moduleConfigFile, err)
	}
	if config.Dependencies == nil {
		config.Dependencies = map[string]GitDependency{}
	}
	for name, dependency := range config.Dependencies {
		if !validPackageSpecifier(name) {
			return projectModuleConfig{}, fmt.Errorf("invalid dependency name %q in %s", name, moduleConfigFile)
		}
		if err := validateGitDependency(dependency); err != nil {
			return projectModuleConfig{}, fmt.Errorf("dependency %q: %w", name, err)
		}
	}
	return config, nil
}

func ensureSingleYAMLDocument(decoder *yaml.Decoder) error {
	var extra interface{}
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return fmt.Errorf("multiple YAML documents are not supported")
}

func readModuleLock(path string) (moduleLock, error) {
	if err := rejectLegacyFile(path, legacyModuleLock, moduleLockFile); err != nil {
		return moduleLock{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return moduleLock{Version: 1, Dependencies: map[string]lockedPackage{}}, nil
	}
	if err != nil {
		return moduleLock{}, fmt.Errorf("failed to read %s: %w", moduleLockFile, err)
	}
	if len(data) > maxConfigBytes {
		return moduleLock{}, fmt.Errorf("%s exceeds the %d-byte limit", moduleLockFile, maxConfigBytes)
	}
	var lock moduleLock
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&lock); err != nil {
		return moduleLock{}, fmt.Errorf("invalid %s: %w", moduleLockFile, err)
	}
	if err := ensureSingleYAMLDocument(decoder); err != nil {
		return moduleLock{}, fmt.Errorf("invalid %s: %w", moduleLockFile, err)
	}
	if lock.Version != 1 {
		return moduleLock{}, fmt.Errorf("unsupported %s version %d", moduleLockFile, lock.Version)
	}
	if lock.Dependencies == nil {
		lock.Dependencies = map[string]lockedPackage{}
	}
	for name, dependency := range lock.Dependencies {
		if !validPackageSpecifier(name) {
			return moduleLock{}, fmt.Errorf("invalid dependency name %q in %s", name, moduleLockFile)
		}
		if !fullCommitHash.MatchString(dependency.Commit) {
			return moduleLock{}, fmt.Errorf("dependency %q has an invalid commit in %s", name, moduleLockFile)
		}
		if !fullSHA256Hash.MatchString(dependency.SHA256) {
			return moduleLock{}, fmt.Errorf("dependency %q has an invalid SHA-256 in %s", name, moduleLockFile)
		}
		if err := validateGitDependency(GitDependency{
			Git: dependency.Git, Ref: dependency.Ref, Subdir: dependency.Subdir,
		}); err != nil {
			return moduleLock{}, fmt.Errorf("invalid locked dependency %q: %w", name, err)
		}
	}
	return lock, nil
}

func rejectLegacyFile(path, legacyName, currentName string) error {
	legacyPath := filepath.Join(filepath.Dir(path), legacyName)
	if _, err := os.Lstat(legacyPath); err == nil {
		return fmt.Errorf("legacy file %q is unsupported; rename it to %q", legacyName, currentName)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to inspect legacy file %q: %w", legacyName, err)
	}
	return nil
}

func validateGitDependency(dependency GitDependency) error {
	if err := validateGitURL(dependency.Git); err != nil {
		return err
	}
	if strings.TrimSpace(dependency.Ref) == "" {
		return fmt.Errorf("git dependency must specify a non-empty ref")
	}
	if strings.ContainsAny(dependency.Ref, "\x00\r\n") {
		return fmt.Errorf("git ref contains invalid characters")
	}
	if dependency.Subdir != "" {
		if filepath.IsAbs(dependency.Subdir) || strings.Contains(dependency.Subdir, `\`) {
			return fmt.Errorf("subdir must be a relative slash-separated path")
		}
		if err := ensurePathWithin(".", filepath.Clean(filepath.FromSlash(dependency.Subdir))); err != nil {
			return fmt.Errorf("subdir must stay inside the repository")
		}
	}
	return nil
}

func validateGitURL(raw string) error {
	if strings.HasPrefix(raw, "git@") && !strings.Contains(raw, "://") {
		host, path, ok := strings.Cut(strings.TrimPrefix(raw, "git@"), ":")
		if !ok || host == "" || path == "" || strings.Contains(path, "\\") {
			return fmt.Errorf("git URL must be a valid HTTPS or SSH repository URL")
		}
		for _, segment := range strings.Split(path, "/") {
			if segment == "." || segment == ".." {
				return fmt.Errorf("git repository path must not contain traversal segments")
			}
		}
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid git URL: %w", err)
	}
	if parsed.User != nil {
		if parsed.Scheme != "ssh" {
			return fmt.Errorf("credentials must not be embedded in HTTPS git URLs")
		}
		if _, hasPassword := parsed.User.Password(); hasPassword {
			return fmt.Errorf("SSH git URLs must not embed passwords")
		}
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("git URL must not contain a query or fragment")
	}
	if parsed.Host == "" || parsed.Path == "" {
		return fmt.Errorf("git URL must include a host and repository path")
	}
	if parsed.Scheme != "https" && parsed.Scheme != "ssh" {
		return fmt.Errorf("git URL scheme must be HTTPS or SSH")
	}
	return nil
}

func (s *projectResolverState) dependenciesFor(importerPath string) (projectModuleConfig, string, error) {
	absoluteImporter, err := filepath.Abs(importerPath)
	if err != nil {
		return projectModuleConfig{}, "", err
	}
	var nearestRoot string
	for packageRoot := range s.packageRoots {
		if ensurePathWithin(packageRoot, absoluteImporter) == nil &&
			(len(packageRoot) > len(nearestRoot)) {
			nearestRoot = packageRoot
		}
	}
	if nearestRoot == "" {
		localRoot, err := findPackageRoot(s.modulesDir, absoluteImporter)
		if err != nil {
			return projectModuleConfig{}, "", err
		}
		nearestRoot = localRoot
	}
	if nearestRoot == "" {
		return s.rootConfig, s.root, nil
	}
	config, err := readProjectModuleConfig(filepath.Join(nearestRoot, moduleConfigFile))
	if err != nil {
		return projectModuleConfig{}, "", err
	}
	return config, nearestRoot, nil
}

func findPackageRoot(modulesDir, importerPath string) (string, error) {
	absoluteModules, err := filepath.Abs(modulesDir)
	if err != nil {
		return "", err
	}
	if err := ensurePathWithin(absoluteModules, importerPath); err != nil {
		return "", nil
	}
	current := filepath.Dir(importerPath)
	for ensurePathWithin(absoluteModules, current) == nil {
		if _, err := os.Lstat(filepath.Join(current, legacyManifestFile)); err == nil {
			return "", fmt.Errorf("legacy file %q is unsupported; rename it to %q", legacyManifestFile, packageManifestFile)
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("failed to inspect legacy package manifest: %w", err)
		}
		if _, err := os.Stat(filepath.Join(current, packageManifestFile)); err == nil {
			return current, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("failed to inspect package manifest: %w", err)
		}
		if current == absoluteModules {
			break
		}
		current = filepath.Dir(current)
	}
	return "", nil
}

func (s *projectResolverState) resolveDependency(importerPath, name string) (resolvedPackage, bool, error) {
	if err := s.initialize(); err != nil {
		return resolvedPackage{}, false, err
	}
	config, ownerRoot, err := s.dependenciesFor(importerPath)
	if err != nil {
		return resolvedPackage{}, false, err
	}
	dependency, ok := config.Dependencies[name]
	if !ok {
		return resolvedPackage{}, false, nil
	}
	resolved, err := s.resolveDependencyGraph(name, dependency)
	if err != nil {
		return resolvedPackage{}, true, err
	}
	if err := s.writeLock(); err != nil {
		return resolvedPackage{}, true, err
	}
	if ownerRoot != s.root {
		s.packageRoots[ownerRoot] = name
	}
	return resolved, true, nil
}

func (s *projectResolverState) resolveDependencyGraph(name string, dependency GitDependency) (resolvedPackage, error) {
	if existing, ok := s.resolved[name]; ok {
		if existing.Dependency != dependency {
			return resolvedPackage{}, fmt.Errorf(
				"dependency conflict for %q: %q at ref %q conflicts with %q at ref %q",
				name, existing.Dependency.Git, existing.Dependency.Ref, dependency.Git, dependency.Ref,
			)
		}
		return existing, nil
	}

	var repositoryRoot string
	var err error
	locked, hasLock := s.originalLock.Dependencies[name]
	if hasLock && lockMatchesDependency(locked, dependency) {
		if _, err := s.ensureCacheParent(name); err != nil {
			return resolvedPackage{}, err
		}
		repositoryRoot = s.packageCachePath(name, locked.Commit)
		if _, err := os.Stat(repositoryRoot); errors.Is(err, os.ErrNotExist) {
			repositoryRoot, err = s.cloneDependency(name, dependency, locked.Commit)
			if err != nil {
				return resolvedPackage{}, err
			}
		} else if err != nil {
			return resolvedPackage{}, fmt.Errorf("failed to inspect cached dependency %q: %w", name, err)
		}
	} else {
		var commit string
		repositoryRoot, commit, err = s.cloneDependencyAtRef(name, dependency)
		if err != nil {
			return resolvedPackage{}, err
		}
		locked.Commit = commit
	}

	packageRoot, err := dependencyPackageRoot(repositoryRoot, dependency.Subdir)
	if err != nil {
		return resolvedPackage{}, fmt.Errorf("dependency %q: %w", name, err)
	}
	hash, err := hashPackageTree(packageRoot)
	if err != nil {
		return resolvedPackage{}, fmt.Errorf("failed to verify package %q contents: %w", name, err)
	}
	if hasLock && lockMatchesDependency(locked, dependency) && locked.SHA256 != "" && hash != locked.SHA256 {
		return resolvedPackage{}, fmt.Errorf("cached dependency %q failed SHA-256 verification; remove its cache directory and retry", name)
	}

	manifest, entryPath, err := readPackageManifest(packageRoot, name)
	if err != nil {
		return resolvedPackage{}, err
	}
	locked.Git = dependency.Git
	locked.Ref = dependency.Ref
	locked.Subdir = dependency.Subdir
	locked.SHA256 = hash
	locked.Version = manifest.Version
	pkg := resolvedPackage{
		Dependency: dependency,
		Lock:       locked,
		Root:       packageRoot,
		Entry:      entryPath,
	}
	previousLock, hadPreviousLock := s.currentLock[name]
	s.resolved[name] = pkg
	s.packageRoots[packageRoot] = name
	s.currentLock[name] = locked

	config, err := readProjectModuleConfig(filepath.Join(packageRoot, moduleConfigFile))
	if err != nil {
		return resolvedPackage{}, err
	}
	names := make([]string, 0, len(config.Dependencies))
	for childName := range config.Dependencies {
		names = append(names, childName)
	}
	sort.Strings(names)
	for _, childName := range names {
		child, err := s.resolveDependencyGraph(childName, config.Dependencies[childName])
		if err != nil {
			delete(s.resolved, name)
			delete(s.packageRoots, packageRoot)
			if hadPreviousLock {
				s.currentLock[name] = previousLock
			} else {
				delete(s.currentLock, name)
			}
			return resolvedPackage{}, fmt.Errorf("dependency %q required by %q: %w", childName, name, err)
		}
		_ = child
	}
	return pkg, nil
}

func lockMatchesDependency(locked lockedPackage, dependency GitDependency) bool {
	return locked.Git == dependency.Git && locked.Ref == dependency.Ref && locked.Subdir == dependency.Subdir
}

func dependencyPackageRoot(repositoryRoot, subdir string) (string, error) {
	root, err := filepath.Abs(repositoryRoot)
	if err != nil {
		return "", err
	}
	packageRoot := root
	if subdir != "" {
		packageRoot = filepath.Join(root, filepath.FromSlash(subdir))
	}
	packageRoot, err = filepath.EvalSymlinks(packageRoot)
	if err != nil {
		return "", fmt.Errorf("package subdirectory %q was not found: %w", subdir, err)
	}
	if err := ensurePathWithin(root, packageRoot); err != nil {
		return "", fmt.Errorf("package subdirectory %q escapes the repository", subdir)
	}
	info, err := os.Stat(packageRoot)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("package subdirectory %q must be a directory", subdir)
	}
	return packageRoot, nil
}

func (s *projectResolverState) writeLock() error {
	lock := moduleLock{Version: 1, Dependencies: s.currentLock}
	data, err := yaml.Marshal(lock)
	if err != nil {
		return fmt.Errorf("failed to encode %s: %w", moduleLockFile, err)
	}
	temp, err := os.CreateTemp(s.root, ".modules.lock-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", moduleLockFile, err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("failed to write %s: %w", moduleLockFile, err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("failed to sync %s: %w", moduleLockFile, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", moduleLockFile, err)
	}
	if err := os.Chmod(tempName, 0644); err != nil {
		return fmt.Errorf("failed to set permissions on %s: %w", moduleLockFile, err)
	}
	if err := os.Rename(tempName, s.lockPath); err != nil {
		return fmt.Errorf("failed to update %s: %w", moduleLockFile, err)
	}
	return nil
}

func (s *projectResolverState) packageCachePath(name, commit string) string {
	return filepath.Join(s.cacheDir, filepath.FromSlash(name), commit)
}

func (s *projectResolverState) cloneDependencyAtRef(name string, dependency GitDependency) (string, string, error) {
	packageRoot, repo, err := s.cloneGit(name, dependency, dependency.Ref, false)
	if err != nil {
		return "", "", err
	}
	head, err := repo.Head()
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve HEAD for dependency %q: %w", name, err)
	}
	commit := head.Hash().String()
	if fullCommitHash.MatchString(dependency.Ref) {
		commit = strings.ToLower(dependency.Ref)
	}
	target := s.packageCachePath(name, commit)
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", "", fmt.Errorf("failed to create cache directory for %q: %w", name, err)
	}
	if _, err := os.Lstat(target); err == nil {
		cachedPackageRoot, err := dependencyPackageRoot(target, dependency.Subdir)
		if err != nil {
			_ = os.RemoveAll(packageRoot)
			return "", "", fmt.Errorf("existing cache for dependency %q is invalid: %w", name, err)
		}
		freshPackageRoot, err := dependencyPackageRoot(packageRoot, dependency.Subdir)
		if err != nil {
			_ = os.RemoveAll(packageRoot)
			return "", "", err
		}
		cachedHash, err := hashPackageTree(cachedPackageRoot)
		if err != nil {
			_ = os.RemoveAll(packageRoot)
			return "", "", fmt.Errorf("failed to verify existing cache for dependency %q: %w", name, err)
		}
		freshHash, err := hashPackageTree(freshPackageRoot)
		if err != nil {
			_ = os.RemoveAll(packageRoot)
			return "", "", fmt.Errorf("failed to verify downloaded package %q: %w", name, err)
		}
		_ = os.RemoveAll(packageRoot)
		if cachedHash != freshHash {
			return "", "", fmt.Errorf("existing cache for dependency %q does not match the resolved repository; remove its cache directory and retry", name)
		}
		return target, commit, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(packageRoot)
		return "", "", fmt.Errorf("failed to inspect existing cache for dependency %q: %w", name, err)
	}
	if err := os.Rename(packageRoot, target); err != nil {
		_ = os.RemoveAll(packageRoot)
		return "", "", fmt.Errorf("failed to install dependency %q into cache: %w", name, err)
	}
	return target, commit, nil
}

func (s *projectResolverState) cloneDependency(name string, dependency GitDependency, commit string) (string, error) {
	root, repo, err := s.cloneGit(name, dependency, commit, true)
	if err != nil {
		return "", err
	}
	head, err := repo.Head()
	if err != nil {
		_ = os.RemoveAll(root)
		return "", fmt.Errorf("failed to inspect dependency %q: %w", name, err)
	}
	if head.Hash().String() != commit {
		worktree, err := repo.Worktree()
		if err != nil {
			_ = os.RemoveAll(root)
			return "", err
		}
		if err := worktree.Checkout(&git.CheckoutOptions{Hash: plumbing.NewHash(commit)}); err != nil {
			_ = os.RemoveAll(root)
			return "", fmt.Errorf("locked commit %s for dependency %q is unavailable: %w", commit, name, err)
		}
	}
	target := s.packageCachePath(name, commit)
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		_ = os.RemoveAll(root)
		return "", fmt.Errorf("failed to create cache directory for %q: %w", name, err)
	}
	if err := os.Rename(root, target); err != nil {
		_ = os.RemoveAll(root)
		return "", fmt.Errorf("failed to install dependency %q into cache: %w", name, err)
	}
	return target, nil
}

func (s *projectResolverState) cloneGit(name string, dependency GitDependency, ref string, locked bool) (string, *git.Repository, error) {
	cacheParent, err := s.ensureCacheParent(name)
	if err != nil {
		return "", nil, err
	}
	tempRoot, err := os.MkdirTemp(cacheParent, ".download-")
	if err != nil {
		return "", nil, fmt.Errorf("failed to prepare dependency download: %w", err)
	}

	auth, closeAuth, err := gitAuth(dependency.Git)
	if err != nil {
		return "", nil, fmt.Errorf("dependency %q: %w", name, err)
	}
	if closeAuth != nil {
		defer closeAuth()
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitOperationTimeout)
	defer cancel()
	selection, err := resolveGitRef(ctx, dependency.Git, ref, auth, locked)
	if err != nil {
		return "", nil, fmt.Errorf("failed to resolve ref %q for dependency %q: %w", ref, name, err)
	}
	cloneOptions := &git.CloneOptions{
		URL:               dependency.Git,
		Auth:              auth,
		RecurseSubmodules: git.NoRecurseSubmodules,
		Tags:              git.NoTags,
	}
	if selection != "" && !fullCommitHash.MatchString(selection) {
		cloneOptions.ReferenceName = plumbing.ReferenceName(selection)
		cloneOptions.SingleBranch = true
		cloneOptions.Depth = 1
	}
	repo, err := git.PlainCloneContext(ctx, tempRoot, false, cloneOptions)
	if err != nil {
		_ = os.RemoveAll(tempRoot)
		return "", nil, fmt.Errorf("failed to clone repository %q: %w", dependency.Git, err)
	}
	worktree, err := repo.Worktree()
	if err != nil {
		_ = os.RemoveAll(tempRoot)
		return "", nil, err
	}
	if fullCommitHash.MatchString(selection) {
		if err := worktree.Checkout(&git.CheckoutOptions{Hash: plumbing.NewHash(selection)}); err != nil {
			_ = os.RemoveAll(tempRoot)
			return "", nil, fmt.Errorf("locked commit %s is unavailable: %w", selection, err)
		}
	} else if selection != "" {
		if err := worktree.Checkout(&git.CheckoutOptions{Branch: plumbing.ReferenceName(selection)}); err != nil {
			_ = os.RemoveAll(tempRoot)
			return "", nil, fmt.Errorf("failed to check out ref %s: %w", selection, err)
		}
	}
	if err := rejectGitSubmodules(repo); err != nil {
		_ = os.RemoveAll(tempRoot)
		return "", nil, err
	}
	return tempRoot, repo, nil
}

func resolveGitRef(ctx context.Context, rawURL, ref string, auth transport.AuthMethod, locked bool) (string, error) {
	if fullCommitHash.MatchString(ref) {
		return strings.ToLower(ref), nil
	}
	if locked {
		return ref, nil
	}
	remote := git.NewRemote(gitmemory.NewStorage(), &gitconfig.RemoteConfig{
		Name: git.DefaultRemoteName,
		URLs: []string{rawURL},
	})
	refs, err := remote.ListContext(ctx, &git.ListOptions{Auth: auth})
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(ref, "refs/tags/") {
		for _, candidate := range refs {
			if candidate.Name().String() == ref {
				return ref, nil
			}
		}
		return "", fmt.Errorf("ref %q was not found", ref)
	}
	if strings.Contains(ref, "/") && !strings.HasPrefix(ref, "refs/") {
		return "", fmt.Errorf("use a full refs/heads/ or refs/tags/ name for refs containing slashes")
	}
	branch := "refs/heads/" + ref
	tag := "refs/tags/" + ref
	hasBranch, hasTag := false, false
	for _, candidate := range refs {
		hasBranch = hasBranch || candidate.Name().String() == branch
		hasTag = hasTag || candidate.Name().String() == tag
	}
	if hasBranch && hasTag {
		return "", fmt.Errorf("ref %q is ambiguous; use refs/heads/%s or refs/tags/%s", ref, ref, ref)
	}
	if hasBranch {
		return branch, nil
	}
	if hasTag {
		return tag, nil
	}
	return "", fmt.Errorf("branch or tag %q was not found", ref)
}

func gitAuth(rawURL string) (transport.AuthMethod, func(), error) {
	endpoint, err := transport.NewEndpoint(rawURL)
	if err != nil {
		return nil, nil, err
	}
	if endpoint.Protocol != "ssh" {
		return nil, nil, nil
	}
	socket := os.Getenv("SSH_AUTH_SOCK")
	if socket == "" {
		return nil, nil, fmt.Errorf("SSH dependency requires SSH_AUTH_SOCK with an unlocked key")
	}
	connection, err := net.Dial("unix", socket)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to connect to SSH agent: %w", err)
	}
	sshAgent := agent.NewClient(connection)
	hostKeyCallback, err := gitssh.NewKnownHostsCallback()
	if err != nil {
		_ = connection.Close()
		return nil, nil, fmt.Errorf("failed to load SSH known_hosts: %w", err)
	}
	username := endpoint.User
	if username == "" {
		username = gitssh.DefaultUsername
	}
	auth := &gitssh.PublicKeysCallback{
		User:     username,
		Callback: sshAgent.Signers,
		HostKeyCallbackHelper: gitssh.HostKeyCallbackHelper{
			HostKeyCallback: hostKeyCallback,
		},
	}
	return auth, func() { _ = connection.Close() }, nil
}

func rejectGitSubmodules(repo *git.Repository) error {
	head, err := repo.Head()
	if err != nil {
		return err
	}
	commit, err := repo.CommitObject(head.Hash())
	if err != nil {
		return err
	}
	tree, err := commit.Tree()
	if err != nil {
		return err
	}
	return walkGitTreeForSubmodules(repo, tree)
}

func walkGitTreeForSubmodules(repo *git.Repository, tree *object.Tree) error {
	for _, entry := range tree.Entries {
		if entry.Mode == filemode.Submodule {
			return fmt.Errorf("git submodules are not supported")
		}
		if entry.Mode != filemode.Dir {
			continue
		}
		child, err := repo.TreeObject(entry.Hash)
		if err != nil {
			return err
		}
		if err := walkGitTreeForSubmodules(repo, child); err != nil {
			return err
		}
	}
	return nil
}

func readPackageManifest(packageRoot, specifier string) (packageManifest, string, error) {
	if err := rejectLegacyFile(filepath.Join(packageRoot, packageManifestFile), legacyManifestFile, packageManifestFile); err != nil {
		return packageManifest{}, "", err
	}
	manifestPath := filepath.Join(packageRoot, packageManifestFile)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return packageManifest{}, "", fmt.Errorf("failed to read manifest for package %q: %w", specifier, err)
	}
	if len(data) > maxConfigBytes {
		return packageManifest{}, "", fmt.Errorf("manifest for package %q exceeds the %d-byte limit", specifier, maxConfigBytes)
	}
	var manifest packageManifest
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&manifest); err != nil {
		return packageManifest{}, "", fmt.Errorf("failed to read manifest for package %q: %w", specifier, err)
	}
	if err := ensureSingleYAMLDocument(decoder); err != nil {
		return packageManifest{}, "", fmt.Errorf("invalid manifest for package %q: %w", specifier, err)
	}
	if manifest.Name == "" {
		return packageManifest{}, "", fmt.Errorf("manifest for package %q must define a name", specifier)
	}
	if manifest.Name != specifier {
		return packageManifest{}, "", fmt.Errorf("package name in manifest %q does not match import specifier or dependency name %q", manifest.Name, specifier)
	}
	if manifest.Entry == "" {
		return packageManifest{}, "", fmt.Errorf("manifest for package %q must define an entry", specifier)
	}
	if filepath.IsAbs(manifest.Entry) {
		return packageManifest{}, "", fmt.Errorf("entry for package %q must be relative to the package directory", specifier)
	}
	entryPath := filepath.Clean(filepath.Join(packageRoot, filepath.FromSlash(manifest.Entry)))
	if err := ensurePathWithin(packageRoot, entryPath); err != nil {
		return packageManifest{}, "", fmt.Errorf("entry for package %q must stay inside the package directory", specifier)
	}
	if filepath.Ext(entryPath) != ".gts" {
		return packageManifest{}, "", fmt.Errorf("entry for package %q must use the .gts extension", specifier)
	}
	entryPath, err = filepath.EvalSymlinks(entryPath)
	if err != nil {
		return packageManifest{}, "", fmt.Errorf("entry for package %q was not found: %w", specifier, err)
	}
	if err := ensurePathWithin(packageRoot, entryPath); err != nil {
		return packageManifest{}, "", fmt.Errorf("entry for package %q must stay inside the package directory", specifier)
	}
	info, err := os.Stat(entryPath)
	if err != nil {
		return packageManifest{}, "", err
	}
	if !info.Mode().IsRegular() {
		return packageManifest{}, "", fmt.Errorf("entry for package %q must be a regular file", specifier)
	}
	return manifest, entryPath, nil
}

func hashPackageTree(root string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	var totalBytes int64
	var fileCount int
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if path == filepath.Join(root, ".git") && entry.IsDir() {
			return filepath.SkipDir
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not allowed in package sources: %s", relative)
		}
		if entry.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type in package sources: %s", relative)
		}
		fileCount++
		if fileCount > maxPackageFiles {
			return fmt.Errorf("package exceeds the %d-file limit", maxPackageFiles)
		}
		if info.Size() < 0 || totalBytes+info.Size() > maxPackageBytes {
			return fmt.Errorf("package exceeds the %d-byte limit", maxPackageBytes)
		}
		totalBytes += info.Size()
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%d:%s:%d:", len(relative), filepath.ToSlash(relative), len(content))
		_, _ = hash.Write(content)
		_, _ = hash.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
