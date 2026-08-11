package generator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nicexiaonie/gpostgresql/internal/metadata"
)

// Discoverer is implemented by PostgreSQL metadata discovery.
type Discoverer interface {
	Discover(context.Context, ...string) ([]metadata.Table, error)
}

// Generate discovers metadata, renders models, then atomically replaces outputs.
func Generate(ctx context.Context, discoverer Discoverer, config Config) ([]string, error) {
	tables, err := discoverer.Discover(ctx, config.Schemas...)
	if err != nil {
		return nil, fmt.Errorf("generator: discover metadata: %w", err)
	}
	return GenerateTables(config, tables)
}

// GenerateTables renders supplied metadata and writes single or per-table files.
func GenerateTables(config Config, tables []metadata.Table) ([]string, error) {
	if config.OutputDir == "" {
		return nil, fmt.Errorf("generator: output directory must not be empty")
	}
	if err := os.MkdirAll(config.OutputDir, 0o755); err != nil {
		return nil, fmt.Errorf("generator: create output directory: %w", err)
	}
	selected := filterAndSortTables(tables, config.Tables)
	if !config.SeparateFiles {
		if config.OutputFile == "" {
			config.OutputFile = "models.go"
		}
		content, unknown, err := Render(config, selected)
		if err != nil {
			return nil, err
		}
		if err := atomicWriteFile(filepath.Join(config.OutputDir, config.OutputFile), content, 0o644); err != nil {
			return nil, err
		}
		return unknown, nil
	}

	unknownSet := make(map[string]struct{})
	files := make(map[string][]byte, len(selected))
	for _, table := range selected {
		content, unknown, err := Render(config, []metadata.Table{table})
		if err != nil {
			return nil, err
		}
		for _, value := range unknown {
			unknownSet[value] = struct{}{}
		}
		fileName := safeFileName(table.Schema + "_" + table.Name + "_model.go")
		files[filepath.Join(config.OutputDir, fileName)] = content
	}
	if err := atomicWriteFiles(files, 0o644); err != nil {
		return nil, err
	}
	return sortedUnknownTypes(unknownSet), nil
}

func atomicWriteFiles(files map[string][]byte, mode os.FileMode) error {
	type stagedFile struct {
		target    string
		temporary string
		backup    string
	}
	staged := make([]stagedFile, 0, len(files))
	cleanup := func() {
		for _, file := range staged {
			if file.temporary != "" {
				os.Remove(file.temporary)
			}
			if file.backup != "" {
				os.Remove(file.backup)
			}
		}
	}
	defer cleanup()

	for _, target := range sortedPaths(files) {
		temporary, err := writeTemporaryFile(target, files[target], mode)
		if err != nil {
			return err
		}
		staged = append(staged, stagedFile{target: target, temporary: temporary})
	}
	for i := range staged {
		if _, err := os.Stat(staged[i].target); err == nil {
			backup, err := reserveBackupPath(staged[i].target)
			if err != nil {
				return fmt.Errorf("generator: reserve backup for %s: %w", staged[i].target, err)
			}
			if err := os.Rename(staged[i].target, backup); err != nil {
				return fmt.Errorf("generator: backup %s: %w", staged[i].target, err)
			}
			staged[i].backup = backup
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("generator: inspect %s: %w", staged[i].target, err)
		}
		if err := os.Rename(staged[i].temporary, staged[i].target); err != nil {
			for rollback := i; rollback >= 0; rollback-- {
				os.Remove(staged[rollback].target)
				if staged[rollback].backup != "" {
					os.Rename(staged[rollback].backup, staged[rollback].target)
					staged[rollback].backup = ""
				}
			}
			return fmt.Errorf("generator: replace %s: %w", staged[i].target, err)
		}
		staged[i].temporary = ""
	}
	return nil
}

func writeTemporaryFile(target string, content []byte, mode os.FileMode) (path string, err error) {
	temporary, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+"-*")
	if err != nil {
		return "", fmt.Errorf("generator: create temporary file for %s: %w", target, err)
	}
	path = temporary.Name()
	defer func() {
		if err != nil {
			temporary.Close()
			os.Remove(path)
		}
	}()
	if err = temporary.Chmod(mode); err == nil {
		_, err = temporary.Write(content)
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("generator: stage %s: %w", target, err)
	}
	return path, nil
}

func reserveBackupPath(target string) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+"-backup-*")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	if err := os.Remove(path); err != nil {
		return "", err
	}
	return path, nil
}

func atomicWriteFile(path string, content []byte, mode os.FileMode) error {
	return atomicWriteFiles(map[string][]byte{path: content}, mode)
}

func safeFileName(value string) string {
	value = strings.ToLower(value)
	var result strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' {
			result.WriteRune(r)
		} else {
			result.WriteByte('_')
		}
	}
	return result.String()
}

func sortedPaths(paths map[string][]byte) []string {
	result := make([]string, 0, len(paths))
	for path := range paths {
		result = append(result, path)
	}
	sort.Strings(result)
	return result
}
