package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type replacements struct {
	namespacePrefix   string
	namespaceOrC      string
	namespaceDot      string
	namespacedOrgSlug string
	rawNamespace      string
}

type stats struct {
	renamed int
	updated int
}

func buildReplacements(namespace string, namespacedOrg bool) replacements {
	ns := strings.TrimSpace(namespace)
	r := replacements{rawNamespace: ns}
	if namespacedOrg {
		if ns != "" {
			r.namespacePrefix = ns + "__"
			r.namespaceOrC = ns
			r.namespaceDot = ns + "."
			r.namespacedOrgSlug = ns + "__"
		} else {
			// No namespace provided but still treat org as namespaced
			r.namespacePrefix = ""
			r.namespaceOrC = ""
			r.namespaceDot = ""
		}
		return r
	}

	// Unmanaged / non-namespaced org: tokens collapse, but we still keep rawNamespace
	// so we can strip existing prefixes.
	r.namespacePrefix = ""
	r.namespaceOrC = "c"
	r.namespaceDot = ""
	r.namespacedOrgSlug = ""
	return r
}

func replaceContent(content string, r replacements) string {
	replaced := strings.ReplaceAll(content, "%%%NAMESPACE%%%", r.namespacePrefix)
	replaced = strings.ReplaceAll(replaced, "%%%NAMESPACE_OR_C%%%", r.namespaceOrC)
	replaced = strings.ReplaceAll(replaced, "%%%NAMESPACE_DOT%%%", r.namespaceDot)
	if r.rawNamespace != "" && r.namespacePrefix == "" {
		// Strip existing namespace references when targeting unmanaged output.
		prefix := r.rawNamespace + "__"
		replaced = strings.ReplaceAll(replaced, prefix, "")
		dot := r.rawNamespace + "."
		replaced = strings.ReplaceAll(replaced, dot, "")
	}
	return replaced
}

func replaceFilename(name string, r replacements, namespacedOrg bool) string {
	replaced := strings.ReplaceAll(name, "___NAMESPACED_ORG___", r.namespacedOrgSlug)
	replaced = strings.ReplaceAll(replaced, "___NAMESPACE___", r.namespacePrefix)

	if r.rawNamespace == "" {
		return replaced
	}

	prefix := r.rawNamespace + "__"
	if namespacedOrg {
		// In namespaced mode, leave explicit prefixes alone.
		return replaced
	}

	// Strip leading namespace prefixes for unmanaged output.
	replaced = strings.TrimPrefix(replaced, prefix)
	return replaced
}

func processFile(path string, info fs.DirEntry, r replacements, namespacedOrg, dryRun, verbose bool, stats *stats) error {
	dir := filepath.Dir(path)
	base := filepath.Base(path)

	// Rename file if it contains tokens
	newBase := replaceFilename(base, r, namespacedOrg)
	newPath := path
	renameChanged := false
	if newBase != base {
		newPath = filepath.Join(dir, newBase)
		renameChanged = true
		fmt.Printf("rename: %s -> %s\n", path, newPath)
		if !dryRun {
			if err := os.Rename(path, newPath); err != nil {
				return fmt.Errorf("rename %s -> %s: %w", path, newPath, err)
			}
		}
		if stats != nil {
			stats.renamed++
		}
	}

	if info.IsDir() {
		// We only rename directories when they matched tokens above.
		return nil
	}

	// Replace tokens in file contents
	readPath := newPath
	if dryRun && renameChanged {
		readPath = path
	}

	data, err := os.ReadFile(readPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", readPath, err)
	}

	content := string(data)
	prefix := r.rawNamespace + "__"
	dotPrefix := r.rawNamespace + "."
	hasTokens := strings.Contains(content, "%%%NAMESPACE%%%") ||
		strings.Contains(content, "%%%NAMESPACE_OR_C%%%") ||
		strings.Contains(content, "%%%NAMESPACE_DOT%%%")

	needsUpdate := hasTokens
	if !needsUpdate && r.rawNamespace != "" && r.namespacePrefix == "" {
		if strings.Contains(content, prefix) || strings.Contains(content, dotPrefix) {
			needsUpdate = true
		}
	}

	if !needsUpdate {
		return nil
	}

	replaced := replaceContent(content, r)

	if replaced == content {
		return nil
	}

	if dryRun {
		fmt.Printf("update: %s\n", newPath)
		if stats != nil {
			stats.updated++
		}
		return nil
	}

	if verbose {
		if renameChanged {
			fmt.Printf("renamed %s -> %s\n", path, newPath)
		}
		fmt.Printf("updating %s\n", newPath)
	}
	if err := os.WriteFile(newPath, []byte(replaced), info.Type().Perm()); err != nil {
		return err
	}
	if stats != nil {
		stats.updated++
	}
	return nil
}

func main() {
	var (
		root          string
		namespace     string
		namespacedOrg bool
		dryRun        bool
		verbose       bool
	)

	flag.StringVar(&root, "path", ".", "Root directory to process")
	flag.StringVar(&namespace, "namespace", "", "Namespace to inject (blank for unmanaged)")
	flag.BoolVar(&namespacedOrg, "namespaced-org", false, "Treat org as namespaced when applying ___NAMESPACED_ORG___ tokens")
	flag.BoolVar(&dryRun, "dry-run", false, "Report changes without modifying files")
	flag.BoolVar(&verbose, "v", false, "Verbose output")
	flag.Parse()

	r := buildReplacements(namespace, namespacedOrg)
	st := &stats{}

	// Helper to skip VCS/metadata control directories anywhere in the tree.
	shouldSkip := func(path string, d fs.DirEntry) bool {
		name := d.Name()
		if name == ".git" || name == ".sfdx" {
			return true
		}
		sep := string(os.PathSeparator)
		skipTokens := []string{sep + ".git" + sep, sep + ".sfdx" + sep}
		for _, token := range skipTokens {
			if strings.Contains(path, token) {
				return true
			}
		}
		return false
	}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if shouldSkip(path, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		return processFile(path, d, r, namespacedOrg, dryRun, verbose, st)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error processing tree: %v\n", err)
		os.Exit(1)
	}

	if dryRun {
		fmt.Printf("dry-run summary: %d file(s) would be renamed, %d file(s) would be updated\n", st.renamed, st.updated)
	}
}
