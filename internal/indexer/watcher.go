package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

var supportedExtensions = map[string]bool{
	".txt": true, ".md": true, ".pdf": true, ".docx": true, ".html": true, ".htm": true, ".markdown": true,
}

type Watcher struct {
	indexer  *IndexerService
	watchDir string
	watcher  *fsnotify.Watcher
}

func NewWatcher(indexer *IndexerService, watchDir string) *Watcher {
	return &Watcher{
		indexer:  indexer,
		watchDir: watchDir,
	}
}

func (w *Watcher) Start(ctx context.Context) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("creating fsnotify watcher: %w", err)
	}
	w.watcher = watcher

	// Watch all subdirectories recursively
	err = filepath.Walk(w.watchDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return watcher.Add(path)
		}
		return nil
	})
	if err != nil {
		watcher.Close()
		return fmt.Errorf("watching %s: %w", w.watchDir, err)
	}

	go w.loop(ctx)
	return nil
}

func (w *Watcher) Stop() error {
	if w.watcher != nil {
		return w.watcher.Close()
	}
	return nil
}

func (w *Watcher) loop(ctx context.Context) {
	// Debounce timer
	var debounceTimer *time.Timer
	pendingFiles := make(map[string]fsnotify.Op)

	processPending := func() {
		for path, op := range pendingFiles {
			if op == fsnotify.Remove || op == fsnotify.Rename {
				if err := w.indexer.RemoveFile(ctx, path); err != nil {
					fmt.Fprintf(os.Stderr, "watcher: remove %s: %v\n", path, err)
				}
			} else {
				if err := w.indexer.IndexFile(ctx, path); err != nil {
					fmt.Fprintf(os.Stderr, "watcher: index %s: %v\n", path, err)
				}
			}
		}
		pendingFiles = make(map[string]fsnotify.Op)
	}

	for {
		select {
		case <-ctx.Done():
			if debounceTimer != nil {
				debounceTimer.Stop()
			}
			return
		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}

			// Watch newly created directories
			if event.Has(fsnotify.Create) {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					_ = w.watcher.Add(event.Name)
					continue
				}
			}

			ext := strings.ToLower(filepath.Ext(event.Name))
			if !supportedExtensions[ext] {
				continue
			}

			if event.Has(fsnotify.Create) || event.Has(fsnotify.Write) {
				pendingFiles[event.Name] = fsnotify.Create
			} else if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
				pendingFiles[event.Name] = fsnotify.Remove
			}

			if debounceTimer != nil {
				debounceTimer.Stop()
			}
			debounceTimer = time.AfterFunc(1*time.Second, processPending)

		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			fmt.Fprintf(os.Stderr, "watcher error: %v\n", err)
		}
	}
}
