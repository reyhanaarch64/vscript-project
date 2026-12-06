package engine

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxZIPEntries = 10_000
	maxZIPBytes   = 100 << 20
	maxZIPArchive = 128 << 20
)

func zipModule() map[string]interface{} {
	return map[string]interface{}{
		"create":  zipCreate,
		"extract": zipExtract,
	}
}

type zipCreateEntry struct {
	source string
	name   string
	size   int64
}

func zipCreate(args []interface{}) (interface{}, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("std.zip.create(archivePath, entries) requires exactly 2 arguments")
	}
	archivePath, ok := args[0].(string)
	if !ok || archivePath == "" {
		return nil, fmt.Errorf("std.zip.create() archivePath must be a non-empty string")
	}
	rawEntries, ok := arrayValues(args[1])
	if !ok {
		return nil, fmt.Errorf("std.zip.create() entries must be an array")
	}
	if len(rawEntries) > maxZIPEntries {
		return nil, fmt.Errorf("std.zip.create() exceeds the %d-entry limit", maxZIPEntries)
	}
	entries := make([]zipCreateEntry, len(rawEntries))
	seen := make(map[string]struct{}, len(rawEntries))
	archivePaths := make(map[string]bool, len(rawEntries))
	var totalBytes int64
	for index, raw := range rawEntries {
		object, ok := raw.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("std.zip.create() entry %d must be an object", index+1)
		}
		source, ok := object["source"].(string)
		if !ok || source == "" {
			return nil, fmt.Errorf("std.zip.create() entry %d source must be a non-empty string", index+1)
		}
		name, ok := object["name"].(string)
		if !ok {
			return nil, fmt.Errorf("std.zip.create() entry %d name must be a string", index+1)
		}
		name, err := validateZIPPath(name, false)
		if err != nil {
			return nil, fmt.Errorf("std.zip.create() entry %d: %w", index+1, err)
		}
		if _, exists := seen[name]; exists {
			return nil, fmt.Errorf("std.zip.create() duplicate archive name %q", name)
		}
		seen[name] = struct{}{}
		if _, exists := archivePaths[name]; exists {
			return nil, fmt.Errorf("std.zip.create() archive name %q conflicts with another entry", name)
		}
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if isDirectory, exists := archivePaths[parent]; exists && !isDirectory {
				return nil, fmt.Errorf("std.zip.create() archive name %q conflicts with file %q", name, parent)
			}
			archivePaths[parent] = true
		}
		archivePaths[name] = false
		info, err := os.Stat(source)
		if err != nil {
			return nil, fmt.Errorf("std.zip.create() cannot inspect source %q: %w", source, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("std.zip.create() source %q must be a regular file", source)
		}
		if info.Size() < 0 || info.Size() > maxZIPBytes-totalBytes {
			return nil, fmt.Errorf("std.zip.create() contents exceed the %d-byte limit", maxZIPBytes)
		}
		totalBytes += info.Size()
		entries[index] = zipCreateEntry{source: source, name: name, size: info.Size()}
	}

	absolutePath, err := filepath.Abs(archivePath)
	if err != nil {
		return nil, fmt.Errorf("std.zip.create() invalid archive path: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(absolutePath), ".geats-zip-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("std.zip.create() cannot create archive: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	writer := zip.NewWriter(temporary)
	for _, entry := range entries {
		source, err := os.Open(entry.source)
		if err != nil {
			_ = writer.Close()
			_ = temporary.Close()
			return nil, fmt.Errorf("std.zip.create() cannot open source %q: %w", entry.source, err)
		}
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(0600)
		output, createErr := writer.CreateHeader(header)
		if createErr == nil {
			var written int64
			written, createErr = io.Copy(output, io.LimitReader(source, entry.size+1))
			if createErr == nil && written != entry.size {
				createErr = fmt.Errorf("source size changed while archiving")
			}
		}
		closeErr := source.Close()
		if createErr != nil || closeErr != nil {
			_ = writer.Close()
			_ = temporary.Close()
			return nil, fmt.Errorf("std.zip.create() failed for %q: %w", entry.source, errorsJoin(createErr, closeErr))
		}
	}
	if err := writer.Close(); err != nil {
		_ = temporary.Close()
		return nil, fmt.Errorf("std.zip.create() failed to finalize archive: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return nil, fmt.Errorf("std.zip.create() failed to sync archive: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return nil, fmt.Errorf("std.zip.create() failed to close archive: %w", err)
	}
	if err := os.Rename(temporaryPath, absolutePath); err != nil {
		return nil, fmt.Errorf("std.zip.create() failed to publish archive: %w", err)
	}
	return nil, nil
}

func zipExtract(args []interface{}) (interface{}, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("std.zip.extract(archivePath, destination) requires exactly 2 arguments")
	}
	archivePath, ok := args[0].(string)
	if !ok || archivePath == "" {
		return nil, fmt.Errorf("std.zip.extract() archivePath must be a non-empty string")
	}
	destination, ok := args[1].(string)
	if !ok || destination == "" {
		return nil, fmt.Errorf("std.zip.extract() destination must be a non-empty string")
	}
	archiveInfo, err := os.Stat(archivePath)
	if err != nil {
		return nil, fmt.Errorf("std.zip.extract() cannot inspect archive: %w", err)
	}
	if !archiveInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("std.zip.extract() archive must be a regular file")
	}
	if archiveInfo.Size() > maxZIPArchive {
		return nil, fmt.Errorf("std.zip.extract() archive exceeds the %d-byte compressed size limit", maxZIPArchive)
	}
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("std.zip.extract() cannot open archive: %w", err)
	}
	defer reader.Close()
	if len(reader.File) > maxZIPEntries {
		return nil, fmt.Errorf("std.zip.extract() archive exceeds the %d-entry limit", maxZIPEntries)
	}

	type validatedEntry struct {
		file *zip.File
		name string
		dir  bool
	}
	entries := make([]validatedEntry, 0, len(reader.File))
	explicit := make(map[string]bool, len(reader.File))
	paths := make(map[string]bool, len(reader.File))
	var totalBytes uint64
	for _, file := range reader.File {
		isDirectory := file.FileInfo().IsDir()
		name, err := validateZIPPath(file.Name, isDirectory)
		if err != nil {
			return nil, fmt.Errorf("std.zip.extract() unsafe archive entry %q: %w", file.Name, err)
		}
		if file.Mode()&os.ModeSymlink != 0 || (!isDirectory && !file.Mode().IsRegular()) {
			return nil, fmt.Errorf("std.zip.extract() archive entry %q is not a regular file or directory", file.Name)
		}
		if explicit[name] {
			return nil, fmt.Errorf("std.zip.extract() duplicate archive entry %q", name)
		}
		explicit[name] = true
		if existing, exists := paths[name]; exists && existing != isDirectory {
			return nil, fmt.Errorf("std.zip.extract() conflicting archive entry %q", name)
		}
		paths[name] = isDirectory
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if existing, exists := paths[parent]; exists && !existing {
				return nil, fmt.Errorf("std.zip.extract() file entry conflicts with directory %q", parent)
			}
			paths[parent] = true
		}
		if !isDirectory {
			if file.UncompressedSize64 > uint64(maxZIPBytes)-totalBytes {
				return nil, fmt.Errorf("std.zip.extract() archive exceeds the %d-byte expanded size limit", maxZIPBytes)
			}
			totalBytes += file.UncompressedSize64
		}
		entries = append(entries, validatedEntry{file: file, name: name, dir: isDirectory})
	}

	destinationPath, err := filepath.Abs(destination)
	if err != nil {
		return nil, fmt.Errorf("std.zip.extract() invalid destination: %w", err)
	}
	if err := os.MkdirAll(destinationPath, 0700); err != nil {
		return nil, fmt.Errorf("std.zip.extract() cannot create destination: %w", err)
	}
	root, err := filepath.EvalSymlinks(destinationPath)
	if err != nil {
		return nil, fmt.Errorf("std.zip.extract() cannot resolve destination: %w", err)
	}
	for _, entry := range entries {
		target := filepath.Join(root, filepath.FromSlash(entry.name))
		if err := ensurePathWithin(root, target); err != nil {
			return nil, fmt.Errorf("std.zip.extract() entry %q escapes destination", entry.name)
		}
		if entry.dir {
			if err := ensureZIPDirectories(root, entry.name); err != nil {
				return nil, err
			}
			continue
		}
		if err := ensureZIPDirectories(root, path.Dir(entry.name)); err != nil {
			return nil, err
		}
		if err := extractZIPFile(entry.file, target); err != nil {
			return nil, fmt.Errorf("std.zip.extract() failed for %q: %w", entry.name, err)
		}
	}
	return nil, nil
}

func validateZIPPath(name string, directory bool) (string, error) {
	if name == "" || strings.ContainsRune(name, '\\') || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("path must be a non-empty relative slash-separated path")
	}
	cleaned := name
	if directory {
		cleaned = strings.TrimSuffix(cleaned, "/")
	}
	if cleaned == "" || path.IsAbs(cleaned) || path.Clean(cleaned) != cleaned || cleaned == "." {
		return "", fmt.Errorf("path must be clean and relative")
	}
	for _, part := range strings.Split(cleaned, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("path traversal components are not allowed")
		}
		if strings.Contains(part, ":") {
			return "", fmt.Errorf("drive-qualified paths are not allowed")
		}
	}
	return cleaned, nil
}

func ensureZIPDirectories(root, relative string) error {
	if relative == "." || relative == "" {
		return nil
	}
	current := root
	for _, component := range strings.Split(filepath.FromSlash(relative), string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			if err := os.Mkdir(current, 0700); err != nil {
				return fmt.Errorf("std.zip.extract() cannot create directory %q: %w", current, err)
			}
			info, err = os.Lstat(current)
		}
		if err != nil {
			return fmt.Errorf("std.zip.extract() cannot inspect directory %q: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("std.zip.extract() destination component %q is not a real directory", current)
		}
	}
	return nil
}

func extractZIPFile(entry *zip.File, target string) error {
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("cannot create output file: %w", err)
	}
	input, err := entry.Open()
	if err != nil {
		_ = output.Close()
		_ = os.Remove(target)
		return err
	}
	written, copyErr := io.Copy(output, io.LimitReader(input, int64(entry.UncompressedSize64)+1))
	inputErr := input.Close()
	outputErr := output.Close()
	if copyErr == nil && uint64(written) != entry.UncompressedSize64 {
		copyErr = fmt.Errorf("expanded size does not match archive metadata")
	}
	if err := errorsJoin(copyErr, inputErr, outputErr); err != nil {
		_ = os.Remove(target)
		return err
	}
	return nil
}

func errorsJoin(errs ...error) error {
	filtered := make([]error, 0, len(errs))
	for _, err := range errs {
		if err != nil {
			filtered = append(filtered, err)
		}
	}
	return errors.Join(filtered...)
}
