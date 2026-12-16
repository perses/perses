// Copyright The Perses Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package watch

import (
	"context"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	cueparser "cuelang.org/go/cue/parser"
	cuemodfile "cuelang.org/go/mod/modfile"
	"github.com/fsnotify/fsnotify"
	"github.com/perses/common/async"
	"github.com/perses/perses/internal/cli/cmd/dac/build"
	"github.com/perses/perses/internal/cli/opt"
	"github.com/perses/spec/go/common"
	"github.com/sirupsen/logrus"
	"golang.org/x/mod/modfile"
)

const (
	goFileExt  = ".go"
	cueFileExt = ".cue"
)

// fileExists checks if a file or directory exists
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// shouldSkipDirectory checks if a directory should be skipped during file walks.
// It expects the full directory path (not just the base name) so that the build
// directory can be matched precisely by its absolute path.
func (w *watcher) shouldSkipDirectory(path string) bool {
	// Well-known directories are matched by base name since they can appear
	// anywhere in the source tree.
	switch filepath.Base(path) {
	case "vendor", "node_modules", ".git":
		return true
	}

	// Match the build directory by absolute path so that unrelated directories
	// that merely share its base name (e.g. another "dashboards" folder) are not
	// skipped by mistake. The build directory's absolute path is precomputed once
	// at watcher creation time.
	if w.absoluteBuildDir == "" {
		return false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	return absPath == w.absoluteBuildDir
}

// detectModulePaths finds module paths for both Go and CUE projects.
// This information is used to determine if an import is local (part of the project).
func detectModulePaths(sourceDir string) []string {
	var paths []string

	// Check for go.mod
	goModPath := filepath.Join(sourceDir, "go.mod")
	if data, err := os.ReadFile(goModPath); err == nil { //nolint: gosec
		if parsed, err := modfile.Parse(goModPath, data, nil); err == nil && parsed.Module != nil {
			paths = append(paths, parsed.Module.Mod.Path)
		}
	}

	// Check for cue.mod/module.cue
	cueModPath := filepath.Join(sourceDir, "cue.mod", "module.cue")
	if data, err := os.ReadFile(cueModPath); err == nil { //nolint: gosec
		if parsed, err := cuemodfile.Parse(data, cueModPath); err == nil {
			paths = append(paths, parsed.Module)
		}
	}

	return paths
}

// isLocalImport checks if an import path belongs to this project (not a remote dependency)
func (w *watcher) isLocalImport(importPath string) bool {
	// If no module paths detected, fall back to checking all imports (legacy behavior)
	if len(w.modulePaths) == 0 {
		return true
	}

	// Check if the import starts with any of our module paths
	for _, modulePath := range w.modulePaths {
		if strings.HasPrefix(importPath, modulePath+"/") || importPath == modulePath {
			return true
		}
	}

	return false
}

type watcher struct {
	async.SimpleTask
	sourceDir        string
	absoluteBuildDir string
	buildArgs        []string
	debounceDelay    time.Duration
	writer           io.Writer
	errWriter        io.Writer
	buildOption      *build.Option
	modulePaths      []string            // Module paths from go.mod and cue.mod for identifying local imports
	changedFiles     map[string]bool     // Track files changed during debounce period
	dependencyMap    map[string][]string // Maps library files to dashboard files that import them
	allDashboards    map[string]bool     // Track all known dashboard files for deletion detection
}

// newWatcher creates a new file watcher that monitors DaC files and triggers rebuilds
func newWatcher(sourceDir, absoluteBuildDir, outputFormat string, buildArgs []string, debounceDelay common.Duration, writer, errWriter io.Writer) *watcher {
	// Create build option to reuse build logic
	buildOpt := &build.Option{
		DirectoryOption: opt.DirectoryOption{Directory: sourceDir},
		OutputOption:    opt.OutputOption{Output: outputFormat},
		Mode:            "file",
	}
	buildOpt.SetWriter(writer)
	buildOpt.SetErrWriter(errWriter)

	w := &watcher{
		sourceDir:        sourceDir,
		absoluteBuildDir: absoluteBuildDir,
		buildArgs:        buildArgs,
		debounceDelay:    time.Duration(debounceDelay),
		writer:           writer,
		errWriter:        errWriter,
		buildOption:      buildOpt,
		modulePaths:      detectModulePaths(sourceDir),
		changedFiles:     make(map[string]bool),
		dependencyMap:    make(map[string][]string),
	}
	// Build initial dependency map
	w.buildDependencyMap()
	return w
}

// Execute runs the main watch loop, monitoring files and triggering rebuilds on changes
func (w *watcher) Execute(ctx context.Context, _ context.CancelFunc) error {
	fsWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer func() {
		if err := fsWatcher.Close(); err != nil {
			logrus.Warnf("Failed to close file watcher: %v", err)
		}
	}()

	// Watch source directory recursively
	if err := w.addWatchRecursive(fsWatcher, w.sourceDir); err != nil {
		return err
	}

	// Initial build - build all dashboard files
	logrus.Debug("🔨 Running initial build...")
	dashboards := w.findDashboardFiles()
	w.buildDashboards(dashboards)

	var debounceTimer *time.Timer
	var debouncePending bool

	for {
		select {
		case <-ctx.Done():
			logrus.Info("Watch stopped")
			return nil

		case event := <-fsWatcher.Events:
			// Handle deletions (REMOVE or RENAME where file no longer exists)
			if event.Op&fsnotify.Remove != 0 || (event.Op&fsnotify.Rename != 0 && !fileExists(event.Name)) {
				w.handleDeletion(event.Name)
				continue
			}

			// Handle new directories
			if event.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
				if w.handleNewDirectory(fsWatcher, event.Name, &debounceTimer, &debouncePending) {
					continue
				}
			}

			// Handle file events
			w.handleFileEvent(event, &debounceTimer, &debouncePending)

		// Debounce: waits for a pause in file changes before triggering rebuild
		case <-func() <-chan time.Time {
			if debounceTimer != nil {
				return debounceTimer.C
			}
			return nil
		}():
			debouncePending = false
			w.rebuildAffectedFiles()

		case err := <-fsWatcher.Errors:
			logrus.Warnf("⚠️ Watcher error: %v", err)
		}
	}
}

// handleDeletion handles file/directory deletion events
func (w *watcher) handleDeletion(name string) {
	logrus.Debugf("📝 File/directory removed: %s", name)

	// Get list of all dashboards we knew about BEFORE the deletion
	// Must use cached state, not filesystem scan (folder already deleted!)
	dashboardsBefore := make(map[string]bool)
	libsBefore := make(map[string]bool)
	for dash := range w.allDashboards {
		dashboardsBefore[dash] = true
	}

	for lib := range w.dependencyMap {
		libsBefore[lib] = true
	}

	logrus.Debug("   Rebuilding dependency map...")
	w.buildDependencyMap()

	// Remove generated outputs for dashboards that were deleted.
	for dashboard := range dashboardsBefore {
		if !w.allDashboards[dashboard] {
			inputPath, _ := filepath.Rel(w.sourceDir, dashboard)
			logrus.Debugf("   ❌ Dashboard removed: %s", inputPath)
			outputPath := w.buildOption.BuildOutputFilePath(inputPath)
			if err := os.Remove(outputPath); err != nil && !os.IsNotExist(err) {
				logrus.Warnf("   ⚠️  Failed to remove Dashboard output file %s: %v", outputPath, err)
			} else {
				logrus.Infof("   🗑️  Removed Dashboard output file: %s", outputPath)
			}
		}
	}

	// Display the libs removed
	for lib := range libsBefore {
		if len(w.dependencyMap[lib]) == 0 {
			inputPath, _ := filepath.Rel(w.sourceDir, lib)
			logrus.Debugf("   ❌ Library removed: %s", inputPath)
		}
	}

	// A deletion (especially of a library file) can invalidate dependent dashboards; rebuild to refresh outputs.
	w.buildAllDashboards()
}

// handleNewDirectory handles new directory creation events
// Returns true if the event was a directory creation and was handled
func (w *watcher) handleNewDirectory(fsWatcher *fsnotify.Watcher, name string, debounceTimer **time.Timer, debouncePending *bool) bool {
	info, err := os.Stat(name)
	if err != nil || !info.IsDir() {
		return false
	}

	if err := w.addWatchRecursive(fsWatcher, name); err != nil {
		logrus.Errorf("Failed to watch new directory %s: %v", name, err)
		return true
	}

	// Directory created or renamed - scan for existing files and rebuild dependency map
	logrus.Debugf("   New directory detected: %s", name)

	// Scan for dashboard files in the new directory
	// (copying a folder means files are already there, not created individually)
	if err := filepath.Walk(name, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if (ext == goFileExt || ext == cueFileExt) && w.isDashboardFile(path) {
			w.changedFiles[path] = true
			logrus.Debugf("   Found new dashboard: %s", path)
		}
		return nil
	}); err != nil {
		logrus.Warnf("Failed to scan directory %s: %v", name, err)
	}

	// Rebuild dependency map to include new files
	w.buildDependencyMap()

	// Trigger build if we found dashboard files
	if len(w.changedFiles) > 0 {
		w.triggerDebounce(debounceTimer, debouncePending)
	}
	return true
}

// handleFileEvent handles file modification events
func (w *watcher) handleFileEvent(event fsnotify.Event, debounceTimer **time.Timer, debouncePending *bool) {
	// Check if it's a file we care about
	ext := filepath.Ext(event.Name)
	if ext != goFileExt && ext != cueFileExt {
		return
	}

	// Only handle write, create, and rename operations
	if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
		return
	}

	logrus.Debugf("📝 File event: %s (%s)", event.Name, event.Op)

	// Track the changed file
	w.changedFiles[event.Name] = true

	// Rebuild dependency map to discover new files or catch new imports in dashboards
	if event.Op&(fsnotify.Create|fsnotify.Rename) != 0 || w.isDashboardFile(event.Name) {
		w.buildDependencyMap()
	}

	w.triggerDebounce(debounceTimer, debouncePending)
}

// triggerDebounce starts or resets the debounce timer
func (w *watcher) triggerDebounce(debounceTimer **time.Timer, debouncePending *bool) {
	if *debounceTimer == nil {
		*debounceTimer = time.NewTimer(w.debounceDelay)
	} else if !*debouncePending {
		(*debounceTimer).Reset(w.debounceDelay)
	}
	*debouncePending = true
}

// rebuildAffectedFiles rebuilds only the files that changed, with fallback to full rebuild
func (w *watcher) rebuildAffectedFiles() {
	if len(w.changedFiles) == 0 {
		return
	}

	// Get list of changed files
	filesToBuild := make([]string, 0, len(w.changedFiles))
	for file := range w.changedFiles {
		filesToBuild = append(filesToBuild, file)
	}
	// Clear the changed files map
	w.changedFiles = make(map[string]bool)

	logrus.Infof("🔄 Changes detected in %d file(s), rebuilding...", len(filesToBuild))

	// Prepare a set of dashboard files to be built
	dashboardFiles := make(map[string]bool)

	// Check if any changed files are library/shared files (not buildable as main packages)
	// If this is directly dashboards, add them directly into the set of dashboards
	libraryFiles := make(map[string]bool)
	for _, file := range filesToBuild {
		isDash := w.isDashboardFile(file)
		logrus.Debugf("   - %s (library: %v)", file, !isDash)
		if isDash {
			dashboardFiles[file] = true
		} else {
			libraryFiles[file] = true
		}
	}

	// If library files changed, find the affected dashboards and add them to the set of dashboards
	if len(libraryFiles) > 0 {
		affectedDashboards := w.findAffectedDashboards(filesToBuild)
		if len(affectedDashboards) == 0 {
			// Fallback: if we can't determine dependencies, rebuild all
			logrus.Debug("Library file(s) changed (dependencies unknown), rebuilding all dashboards...")
			w.buildAllDashboards()
			return
		}
		logrus.Debugf("Library file(s) changed, will rebuild %d affected dashboard(s)...", len(affectedDashboards))
		if logrus.IsLevelEnabled(logrus.DebugLevel) {
			for _, dashboard := range affectedDashboards {
				relPath, _ := filepath.Rel(w.sourceDir, dashboard)
				logrus.Debugf("   → %s", relPath)
			}
		}
		for _, dashboard := range affectedDashboards {
			dashboardFiles[dashboard] = true
		}
	}

	// Turn back the set into a slice and build all the dashboards
	dashboardFilesSlice := make([]string, 0, len(dashboardFiles))
	for dashboard := range dashboardFiles {
		dashboardFilesSlice = append(dashboardFilesSlice, dashboard)
	}
	w.buildDashboards(dashboardFilesSlice)
}

// buildFile builds a single file using the build option and returns the output path
func (w *watcher) buildFile(file string) (string, error) {
	// Create a temporary build option for this specific file
	fileOpt := &build.Option{
		FileOption:   opt.FileOption{File: file},
		OutputOption: w.buildOption.OutputOption,
		Mode:         "file",
	}
	// Suppress build option's own output - we'll log via logrus instead
	fileOpt.SetWriter(io.Discard)
	fileOpt.SetErrWriter(w.errWriter)

	// Pass build args to the build option
	if err := fileOpt.Complete(w.buildArgs); err != nil {
		return "", err
	}

	err := fileOpt.Execute()
	if err != nil {
		return "", err
	}

	// Compute the output path reusing the same logic as in build command.
	return w.buildOption.BuildOutputFilePath(file), nil
}

// findDashboardFiles finds all dashboard files in the source directory
func (w *watcher) findDashboardFiles() []string {
	var dashboards []string
	if err := filepath.Walk(w.sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if w.shouldSkipDirectory(path) {
				return filepath.SkipDir
			}
			return nil
		}

		ext := filepath.Ext(path)
		if ext == goFileExt || ext == cueFileExt {
			// Check if it's a dashboard file
			if w.isDashboardFile(path) {
				dashboards = append(dashboards, path)
			}
		}
		return nil
	}); err != nil {
		logrus.Warnf("Failed to walk source directory %s: %v", w.sourceDir, err)
	}
	return dashboards
}

// buildAllDashboards builds all dashboard files in the source directory
func (w *watcher) buildAllDashboards() {
	dashboards := w.findDashboardFiles()
	w.buildDashboards(dashboards)
}

// buildDashboards builds given dashboard files in the source directory
func (w *watcher) buildDashboards(dashboards []string) {
	if len(dashboards) == 0 {
		logrus.Warn("⚠️  No dashboard files found")
		return
	}

	logrus.Infof("Building %d dashboard(s)...", len(dashboards))
	hasErrors := false
	successCount := 0

	for _, file := range dashboards {
		outputPath, err := w.buildFile(file)
		if err != nil {
			logrus.Errorf("❌ Build failed for %s: %v", file, err)
			hasErrors = true
		} else {
			logrus.Debugf("Successfully built %s at %s", file, outputPath)
			successCount++
		}
	}

	if hasErrors {
		logrus.Warnf("⚠️ Build completed with errors (%d/%d succeeded)", successCount, len(dashboards))
	} else {
		logrus.Infof("✅ Build successful! (%d dashboard(s))", len(dashboards))
	}
}

// isDashboardFile checks if a file is a dashboard file that should be built directly
func (w *watcher) isDashboardFile(file string) bool {
	ext := filepath.Ext(file)

	switch ext {
	case goFileExt:
		return w.isGoDashboardFile(file)
	case cueFileExt:
		return w.isCueDashboardFile(file)
	}

	return false // Unknown files are not dashboards by default
}

// isGoDashboardFile checks if a Go file is to be considered a dashboard.
// It simply checks if the package is "main"
func (w *watcher) isGoDashboardFile(file string) bool {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, file, nil, parser.PackageClauseOnly)
	if err != nil {
		return false // Can't parse = not a dashboard
	}

	// Go dashboards MUST be "package main"
	return node.Name.Name == "main"
}

// isCueDashboardFile checks if a CUE file is to be considered a dashboard
// No 100% reliable way here, thus we take a heuristic approach based on import patterns and filename
func (w *watcher) isCueDashboardFile(file string) bool {
	content, err := os.ReadFile(file) //nolint: gosec
	if err != nil {
		return false
	}

	// Only the imports are parsed: the syntax of the rest of the file depends on the language version of its module.
	parsed, err := cueparser.ParseFile(file, content, cueparser.ImportsOnly)
	if err != nil {
		return false
	}

	// Strategy 1: Check for named import "dashboardBuilder"
	for imp := range parsed.ImportSpecs() {
		if imp.Name != nil && imp.Name.String() == "dashboardBuilder" {
			return true
		}
	}

	// Strategy 2: Check if filename contains "dashboard"
	if strings.Contains(strings.ToLower(filepath.Base(file)), "dashboard") {
		return true
	}

	return false
}

// findAllDependencies recursively finds all dependencies (direct + transitive) for a file
func (w *watcher) findAllDependencies(file string, visited map[string]bool) map[string]bool {
	deps := make(map[string]bool)

	// Prevent infinite loops from circular imports
	if visited[file] {
		return deps
	}
	visited[file] = true

	// Get direct imports
	imports := w.parseImports(file)

	for _, importPath := range imports {
		libraryFiles := w.resolveImportToFiles(importPath)

		for _, libFile := range libraryFiles {
			// Add this library file
			deps[libFile] = true

			// Recursively get its dependencies (transitive)
			transitiveDeps := w.findAllDependencies(libFile, visited)
			for transFile := range transitiveDeps {
				deps[transFile] = true
			}
		}
	}

	return deps
}

// buildDependencyMap builds a map of library files to dashboards that import them (including transitive dependencies)
func (w *watcher) buildDependencyMap() {
	w.dependencyMap = make(map[string][]string)
	dashboards := w.findDashboardFiles()

	// Track all dashboards for deletion detection
	w.allDashboards = make(map[string]bool)
	for _, dash := range dashboards {
		w.allDashboards[dash] = true
	}

	logrus.Debug("🔍 Building dependency graph (including transitive dependencies)...")

	for _, dashboard := range dashboards {
		// Recursively find ALL dependencies (direct + transitive)
		allDeps := w.findAllDependencies(dashboard, make(map[string]bool))

		for libFile := range allDeps {
			w.dependencyMap[libFile] = append(w.dependencyMap[libFile], dashboard)
		}
	}

	// Log dependency map summary
	if logrus.IsLevelEnabled(logrus.DebugLevel) {
		if len(w.dependencyMap) > 0 {
			logrus.Debugf("   Found %d library file(s) with dependencies", len(w.dependencyMap))
			for libFile, dashboards := range w.dependencyMap {
				relLib, _ := filepath.Rel(w.sourceDir, libFile)
				logrus.Debugf("   - %s → %d dashboard(s)", relLib, len(dashboards))
			}
		} else {
			logrus.Debug("   No library dependencies found")
		}
	}
}

// parseImports extracts import paths from a Go or CUE file
func (w *watcher) parseImports(filePath string) []string {
	ext := filepath.Ext(filePath)
	switch ext {
	case goFileExt:
		return w.parseGoImports(filePath)
	case cueFileExt:
		return w.parseCueImports(filePath)
	}
	return nil
}

// parseGoImports parses import statements from a Go file
func (w *watcher) parseGoImports(filePath string) []string {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ImportsOnly)
	if err != nil {
		return nil
	}

	var imports []string
	for _, imp := range node.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)
		imports = append(imports, importPath)
	}
	return imports
}

// parseCueImports parses import statements from a CUE file
func (w *watcher) parseCueImports(filePath string) []string {
	content, err := os.ReadFile(filePath) //nolint: gosec
	if err != nil {
		return nil
	}

	// Only the imports are parsed: the syntax of the rest of the file depends on the language version of its module.
	file, err := cueparser.ParseFile(filePath, content, cueparser.ImportsOnly)
	if err != nil {
		return nil
	}

	var imports []string
	for imp := range file.ImportSpecs() {
		if imp.Path != nil {
			// Import path includes quotes, so we need to trim them
			importPath := strings.Trim(imp.Path.Value, `"`)
			imports = append(imports, importPath)
		}
	}
	return imports
}

// resolveImportToFiles attempts to resolve an import path to actual library files
func (w *watcher) resolveImportToFiles(importPath string) []string {
	// Skip remote/external imports - we only track local project files
	if !w.isLocalImport(importPath) {
		return nil
	}

	var files []string

	// For local imports, we need to find the directory that matches the import path
	// Import examples:
	//   "dac-example.com/m/mylibrary/variables" -> should match mylibrary/variables/
	//   "dac-example.com/m/mylibrary/panels" -> should match mylibrary/panels/

	// Look for directories matching the import in the source tree
	if err := filepath.Walk(w.sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			return nil
		}

		if w.shouldSkipDirectory(path) {
			return filepath.SkipDir
		}

		// Get relative path from source directory
		relPath, err := filepath.Rel(w.sourceDir, path)
		if err != nil {
			return nil
		}

		// Normalize path separators for comparison
		relPathNormalized := filepath.ToSlash(relPath)

		// Check if the import path ends with this relative path
		// This ensures we match the exact directory structure
		if strings.HasSuffix(importPath, relPathNormalized) ||
			strings.HasSuffix(importPath, "/"+relPathNormalized) {
			// Add all .go and .cue files from this directory (non-recursive)
			entries, err := os.ReadDir(path)
			if err != nil {
				return nil
			}
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				filePath := filepath.Join(path, entry.Name())
				ext := filepath.Ext(filePath)
				if (ext == goFileExt || ext == cueFileExt) && !w.isDashboardFile(filePath) {
					files = append(files, filePath)
				}
			}
			return filepath.SkipDir
		}
		return nil
	}); err != nil {
		logrus.Warnf("Failed to resolve import %s: %v", importPath, err)
	}

	return files
}

// findAffectedDashboards returns dashboard files that depend on the given changed files
func (w *watcher) findAffectedDashboards(changedFiles []string) []string {
	dashboardSet := make(map[string]bool)

	for _, changedFile := range changedFiles {
		if w.isDashboardFile(changedFile) {
			continue
		}

		// Look up dashboards that depend on this library file
		if dashboards, exists := w.dependencyMap[changedFile]; exists {
			for _, dashboard := range dashboards {
				// Check if the dashboard file still exists
				if _, err := os.Stat(dashboard); err == nil {
					dashboardSet[dashboard] = true
				}
			}
		}
	}

	// Convert set to slice
	result := make([]string, 0, len(dashboardSet))
	for dashboard := range dashboardSet {
		result = append(result, dashboard)
	}
	return result
}

// addWatchRecursive recursively adds directories to the file watcher, skipping ignored folders
func (w *watcher) addWatchRecursive(watcher *fsnotify.Watcher, root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if w.shouldSkipDirectory(path) {
				return filepath.SkipDir
			}
			return watcher.Add(path)
		}
		return nil
	})
}

// String returns a human-readable description of the watcher task
func (w *watcher) String() string {
	return "DaC file watcher"
}
