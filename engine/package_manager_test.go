package engine

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func TestReadProjectModuleConfigValidatesGitDependencies(t *testing.T) {
	tests := []struct {
		name        string
		config      string
		wantMessage string
	}{
		{
			name: "HTTPS and SSH sources",
			config: `dependencies:
  csv:
    git: "https://git.example.org/geats/csv.git"
    ref: "v1.2.0"
  private:
    git: "ssh://git@git.example.org/team/libraries.git"
    ref: "refs/heads/main"
    subdir: "packages/private"
`,
		},
		{
			name:        "HTTP is rejected",
			config:      "dependencies:\n  bad:\n    git: http://git.example.org/lib.git\n    ref: main\n",
			wantMessage: "HTTPS or SSH",
		},
		{
			name:        "HTTPS credentials are rejected",
			config:      "dependencies:\n  bad:\n    git: https://user:token@git.example.org/lib.git\n    ref: main\n",
			wantMessage: "credentials must not be embedded",
		},
		{
			name:        "missing ref",
			config:      "dependencies:\n  bad:\n    git: https://git.example.org/lib.git\n",
			wantMessage: "non-empty ref",
		},
		{
			name:        "subdir traversal",
			config:      "dependencies:\n  bad:\n    git: https://git.example.org/lib.git\n    ref: main\n    subdir: ../outside\n",
			wantMessage: "stay inside the repository",
		},
		{
			name:        "unknown key",
			config:      "dependencies:\n  bad:\n    url: https://git.example.org/lib.git\n    ref: main\n",
			wantMessage: "field url not found",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), moduleConfigFile)
			if err := os.WriteFile(path, []byte(test.config), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := readProjectModuleConfig(path)
			if test.wantMessage == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("got %v, want error containing %q", err, test.wantMessage)
			}
		})
	}
}

func TestLegacyModuleConfigurationFilesAreRejected(t *testing.T) {
	root := t.TempDir()
	legacyConfig := filepath.Join(root, "module.yaml")
	if err := os.WriteFile(legacyConfig, []byte("dependencies: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectModuleConfig(filepath.Join(root, moduleConfigFile)); err == nil ||
		!strings.Contains(err.Error(), `rename it to "modules.yaml"`) {
		t.Fatalf("legacy config should be rejected, got %v", err)
	}

	if err := os.Remove(legacyConfig); err != nil {
		t.Fatal(err)
	}
	legacyLock := filepath.Join(root, "module.lock.yaml")
	if err := os.WriteFile(legacyLock, []byte("version: 1\ndependencies: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readModuleLock(filepath.Join(root, moduleLockFile)); err == nil ||
		!strings.Contains(err.Error(), `rename it to "modules.lock.yaml"`) {
		t.Fatalf("legacy lock should be rejected, got %v", err)
	}
}

func TestProjectModuleResolverFetchesLocksAndVerifiesGitPackage(t *testing.T) {
	projectRoot := t.TempDir()
	repositoryRoot := filepath.Join(t.TempDir(), "sample-repo")
	reference := createGitLibrary(t, repositoryRoot, "sample", "")
	gitURL := (&url.URL{Scheme: "file", Path: repositoryRoot}).String()
	dependency := GitDependency{Git: gitURL, Ref: reference}

	resolver, err := NewProjectModuleResolver(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	resolver.state.rootConfig.Dependencies["sample"] = dependency

	source, err := resolver.Resolve(filepath.Join(projectRoot, "main.gts"), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if source.Source != `export function value() { return "loaded"; }` {
		t.Fatalf("unexpected package source: %q", source.Source)
	}
	if !strings.HasPrefix(source.ID, "git:sample@") {
		t.Fatalf("unexpected stable module ID: %q", source.ID)
	}

	locked := resolver.state.currentLock["sample"]
	if locked.Commit == "" || !fullSHA256Hash.MatchString(locked.SHA256) {
		t.Fatalf("incomplete dependency lock entry: %#v", locked)
	}
	if _, err := os.Stat(filepath.Join(projectRoot, moduleLockFile)); err != nil {
		t.Fatalf("dependency lockfile %q was not written: %v", moduleLockFile, err)
	}

	cachePath := filepath.Join(projectRoot, ".geats_modules", ".cache", "sample", locked.Commit)
	if err := os.RemoveAll(cachePath); err != nil {
		t.Fatal(err)
	}
	lockedResolver, err := newResolverWithDependencyLock(projectRoot, dependency, locked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockedResolver.Resolve(filepath.Join(projectRoot, "main.gts"), "sample"); err != nil {
		t.Fatalf("locked commit should be restored from the repository: %v", err)
	}

	if err := os.RemoveAll(repositoryRoot); err != nil {
		t.Fatal(err)
	}
	cachedResolver, err := newResolverWithDependencyLock(projectRoot, dependency, locked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cachedResolver.Resolve(filepath.Join(projectRoot, "main.gts"), "sample"); err != nil {
		t.Fatalf("locked dependency should resolve from cache without remote: %v", err)
	}

	entryPath := filepath.Join(projectRoot, ".geats_modules", ".cache", "sample", locked.Commit, "main.gts")
	if err := os.WriteFile(entryPath, []byte(`export function value() { return "tampered"; }`), 0600); err != nil {
		t.Fatal(err)
	}
	tamperedResolver, err := newResolverWithDependencyLock(projectRoot, dependency, locked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tamperedResolver.Resolve(filepath.Join(projectRoot, "main.gts"), "sample"); err == nil ||
		!strings.Contains(err.Error(), "failed SHA-256 verification") {
		t.Fatalf("tampered cache should be rejected, got %v", err)
	}
}

func newResolverWithDependencyLock(root string, dependency GitDependency, locked lockedPackage) (ProjectModuleResolver, error) {
	state, err := newProjectResolverState(root)
	if err != nil {
		return ProjectModuleResolver{}, err
	}
	state.rootConfig.Dependencies = map[string]GitDependency{"sample": dependency}
	state.originalLock = moduleLock{Version: 1, Dependencies: map[string]lockedPackage{"sample": locked}}
	state.initialized = true
	return ProjectModuleResolver{RootDir: state.root, state: state}, nil
}

func TestProjectModuleResolverSupportsRepositorySubdirectories(t *testing.T) {
	projectRoot := t.TempDir()
	repositoryRoot := filepath.Join(t.TempDir(), "monorepo")
	reference := createGitLibrary(t, repositoryRoot, "sample", "packages/sample")
	resolver, err := NewProjectModuleResolver(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	resolver.state.rootConfig.Dependencies["sample"] = GitDependency{
		Git:    (&url.URL{Scheme: "file", Path: repositoryRoot}).String(),
		Ref:    reference,
		Subdir: "packages/sample",
	}
	source, err := resolver.Resolve(filepath.Join(projectRoot, "main.gts"), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if source.Source != `export function value() { return "loaded"; }` {
		t.Fatalf("unexpected package source: %q", source.Source)
	}
}

func TestProjectModuleResolverSupportsTagRef(t *testing.T) {
	projectRoot := t.TempDir()
	repositoryRoot := filepath.Join(t.TempDir(), "tagged")
	createGitLibrary(t, repositoryRoot, "sample", "")
	repository, err := git.PlainOpen(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	head, err := repository.Head()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreateTag("v1.0.0", head.Hash(), nil); err != nil {
		t.Fatal(err)
	}
	resolver, err := NewProjectModuleResolver(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	resolver.state.rootConfig.Dependencies["sample"] = GitDependency{
		Git: (&url.URL{Scheme: "file", Path: repositoryRoot}).String(),
		Ref: "v1.0.0",
	}
	if _, err := resolver.Resolve(filepath.Join(projectRoot, "main.gts"), "sample"); err != nil {
		t.Fatalf("tag ref should resolve: %v", err)
	}
}

func TestDependencyConflictsAreRejected(t *testing.T) {
	state, err := newProjectResolverState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first := GitDependency{Git: "https://git.example.org/lib.git", Ref: "v1"}
	second := GitDependency{Git: "https://git.example.org/lib.git", Ref: "v2"}
	state.resolved["shared"] = resolvedPackage{Dependency: first}
	if _, err := state.resolveDependencyGraph("shared", second); err == nil ||
		!strings.Contains(err.Error(), "dependency conflict") {
		t.Fatalf("expected conflicting refs to fail, got %v", err)
	}
}

func TestEnsureCacheParentRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	state, err := newProjectResolverState(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(state.cacheDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(state.cacheDir, "sample")); err != nil {
		t.Skipf("symlink not available: %v", err)
	}
	if _, err := state.ensureCacheParent("sample"); err == nil ||
		!strings.Contains(err.Error(), "escapes the cache directory") {
		t.Fatalf("cache symlink escape should be rejected, got %v", err)
	}
}

func TestHashPackageTreeExcludesOnlyRepositoryMetadata(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		".git/config":        "repository metadata",
		"nested/.git/config": "package content",
		"nested/main.gts":    "export let value = 1;",
	} {
		fullPath := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	initial, err := hashPackageTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("changed metadata"), 0600); err != nil {
		t.Fatal(err)
	}
	withoutRepositoryMetadata, err := hashPackageTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if initial != withoutRepositoryMetadata {
		t.Fatal("repository metadata should not affect the package hash")
	}
	if err := os.WriteFile(filepath.Join(root, "nested", ".git", "config"), []byte("tampered package content"), 0600); err != nil {
		t.Fatal(err)
	}
	withNestedGitContent, err := hashPackageTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if initial == withNestedGitContent {
		t.Fatal("nested .git content must be covered by the package hash")
	}
}

func createGitLibrary(t *testing.T, repositoryRoot, name, subdir string) string {
	t.Helper()
	repository, err := git.PlainInit(repositoryRoot, false)
	if err != nil {
		t.Fatal(err)
	}
	worktree, err := repository.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	packageRoot := repositoryRoot
	if subdir != "" {
		packageRoot = filepath.Join(repositoryRoot, filepath.FromSlash(subdir))
	}
	if err := os.MkdirAll(packageRoot, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf("name: %s\nversion: 1.0.0\nentry: main.gts\n", name)
	files := map[string]string{
		"manifest.yaml": manifest,
		"main.gts":      `export function value() { return "loaded"; }`,
	}
	for relative, content := range files {
		path := filepath.Join(packageRoot, relative)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := worktree.Add(filepath.ToSlash(mustRelativePath(t, repositoryRoot, path))); err != nil {
			t.Fatal(err)
		}
	}
	_, err = worktree.Commit("add Geats library", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@example.org"},
	})
	if err != nil {
		t.Fatal(err)
	}
	head, err := repository.Head()
	if err != nil {
		t.Fatal(err)
	}
	return head.Name().Short()
}

func mustRelativePath(t *testing.T, root, path string) string {
	t.Helper()
	relative, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatal(err)
	}
	return relative
}
