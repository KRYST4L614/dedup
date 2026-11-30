package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dedup/internal/chunker"
	"dedup/internal/config"
	"dedup/internal/dedup"
	"dedup/internal/hash"
	"dedup/internal/source"
	"dedup/internal/storage/fs"
	"dedup/internal/storage/mongodb"
)

type Config struct {
	Sources    []string `json:"sources"`
	BlockSizes []int    `json:"block_sizes"`
	Hashes     []string `json:"hashes"`
	Repeats    int      `json:"repeats"`
	MaxFiles   int      `json:"max_files"`
	MaxBytes   int64    `json:"max_bytes"`
	Archive    string   `json:"archive"`
}

func Load(filename string) (Config, error) {

	var cfg Config

	f, err := os.Open(filename)
	if err != nil {
		return cfg, err
	}

	defer f.Close()

	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(&cfg); err != nil {
		return cfg, err
	}

	var extra any

	if err := d.Decode(&extra); err != io.EOF {
		return cfg, fmt.Errorf("bench config must contain exactly one JSON object")
	}

	if len(cfg.Sources) == 0 || len(cfg.BlockSizes) == 0 || len(cfg.Hashes) == 0 || cfg.Repeats < 1 {
		return cfg, fmt.Errorf("sources, block_sizes, hashes and positive repeats are required")
	}

	if cfg.MaxFiles < 0 || cfg.MaxBytes < 0 {
		return cfg, fmt.Errorf("source limits cannot be negative")
	}

	if cfg.Archive == "" {
		cfg.Archive = "auto"
	}

	if cfg.Archive != "auto" && cfg.Archive != "none" && cfg.Archive != "tar.gz" {
		return cfg, fmt.Errorf("invalid archive mode")
	}

	for _, size := range cfg.BlockSizes {
		if err := chunker.ValidateSize(size); err != nil {
			return cfg, err
		}
	}

	for _, algorithm := range cfg.Hashes {
		if _, err := hash.New(algorithm); err != nil {
			return cfg, err
		}
	}

	for _, target := range cfg.Sources {
		if _, err := os.Stat(target); err != nil {
			return cfg, err
		}
	}

	return cfg, nil
}

func Run(ctx context.Context, app config.Config, cfg Config, output, log io.Writer) (err error) {
	if err := app.Validate(); err != nil {
		return err
	}

	if len(app.Database) > 32 {
		return fmt.Errorf("base database name must be at most 32 bytes for bench suffixes")
	}

	root, err := os.MkdirTemp("", "dedup-bench-")
	if err != nil {
		return err
	}

	defer func() {
		if cleanupErr := removeRun(os.TempDir(), root); err == nil {
			err = cleanupErr
		}
	}()

	var results []Result

	defer func() {
		if printErr := PrintResults(output, results); err == nil {
			err = printErr
		}
	}()

	for _, target := range cfg.Sources {
		info, err := os.Stat(target)
		if err != nil {
			return err
		}

		if info.IsDir() {
			abs, _ := filepath.Abs(target)
			rel, err := filepath.Rel(abs, root)
			if err != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))) {
				return fmt.Errorf("benchmark output must be outside source directory %s", target)
			}
		}
	}

	for repeat := 1; repeat <= cfg.Repeats; repeat++ {
		fmt.Fprintf(log, "Repeat %d/%d: undedup\n", repeat, cfg.Repeats)
		undedup, err := runUndedup(ctx, cfg, root, repeat)
		if err != nil {
			return err
		}

		results = append(results, undedup)
		for _, algorithm := range cfg.Hashes {
			for _, blockSize := range cfg.BlockSizes {
				if err := ctx.Err(); err != nil {
					return err
				}

				fmt.Fprintf(
					log,
					"Repeat %d/%d: %s, %d-byte blocks\n",
					repeat,
					cfg.Repeats,
					algorithm,
					blockSize,
				)
				result, err := runDedup(ctx, app, cfg, root, repeat, algorithm, blockSize)
				if err != nil {
					return err
				}

				results = append(results, result)
			}
		}
	}

	return nil
}

func walkSources(ctx context.Context, cfg Config, visit source.Visitor) error {
	for _, target := range cfg.Sources {
		if err := source.Walk(
			ctx,
			target,
			source.Options{
				Archive:  cfg.Archive,
				MaxFiles: cfg.MaxFiles,
				MaxBytes: cfg.MaxBytes,
			},
			visit,
		); err != nil {
			return err
		}
	}

	return nil
}

func runDedup(
	ctx context.Context,
	app config.Config,
	cfg Config,
	root string,
	repeat int,
	algorithm string,
	blockSize int,
) (result Result, err error) {
	id := dedup.NewID()
	dir := filepath.Join(root, id)
	database := app.Database + "_bench_" + id[:16]

	result = Result{
		Mode:      "dedup",
		Repeat:    repeat,
		Hash:      algorithm,
		BlockSize: blockSize,
	}
	h, err := hash.New(algorithm)
	if err != nil {
		return result, err
	}

	store, err := fs.Open(filepath.Join(dir, "blocks"))
	if err != nil {
		return result, err
	}

	defer store.Close()

	repo, err := mongodb.Open(ctx, app.MongoURI, database)
	if err != nil {
		return result, err
	}

	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if dropErr := repo.DropBench(cleanup, database); err == nil && dropErr != nil {
			err = dropErr
		}

		if closeErr := store.Close(); err == nil && closeErr != nil {
			err = closeErr
		}

		if removeErr := removeRun(root, dir); err == nil && removeErr != nil {
			err = removeErr
		}

		_ = repo.Close(cleanup)
	}()

	service := &dedup.Service{Repo: repo, Store: store}

	var ids []string

	start := time.Now()

	err = walkSources(ctx, cfg, func(name string, reader io.Reader) error {
		object, err := service.Upload(
			ctx,
			reader,
			dedup.UploadOptions{
				Name:      name,
				Hasher:    h,
				BlockSize: blockSize,
			},
		)
		if err != nil {
			return err
		}

		ids = append(ids, object.ID)
		result.Files++
		result.LogicalBytes += object.Size
		return nil
	})
	result.WriteSeconds = time.Since(start).Seconds()
	if err != nil {
		return result, err
	}

	if result.Files == 0 {
		return result, fmt.Errorf("no files selected for bench")
	}

	start = time.Now()
	for _, objectID := range ids {
		if _, restoreErr := service.Restore(ctx, objectID, io.Discard); restoreErr != nil {
			return result, restoreErr
		}
	}

	result.ReadSeconds = time.Since(start).Seconds()
	size, err := store.Bytes()
	if err != nil {
		return result, err
	}

	result.Stats, err = repo.Stats(ctx, size)
	if err != nil {
		return result, err
	}

	metadataBytes, err := repo.StorageBytes(ctx)
	if err != nil {
		return result, err
	}

	if result.LogicalBytes > 0 {
		totalBytes := size + metadataBytes
		result.StorageSavingPercent = 100 * (1 - float64(totalBytes)/float64(result.LogicalBytes))
	}

	return result, nil
}

func removeRun(root, dir string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	rel, err := filepath.Rel(absRoot, absDir)
	if err != nil || rel == "." || filepath.IsAbs(rel) || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("refusing to remove run outside %s", absRoot)
	}

	return os.RemoveAll(absDir)
}
