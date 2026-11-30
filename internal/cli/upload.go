package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sabd/internal/chunker"
	"sabd/internal/dedup"
	"sabd/internal/hash"
	"sabd/internal/source"
	"sabd/internal/storage/fs"
	"sabd/internal/storage/mongodb"

	"github.com/spf13/cobra"
)

func (a *app) uploadCommand() *cobra.Command {
	var blockSize, bits, workers, cacheEntries int

	var algorithm string

	var hashOnly bool

	var opt source.Options

	cmd := &cobra.Command{
		Use:   "upload <path-or-url>",
		Short: "Upload a file, directory or streaming tar.gz archive",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			if err := chunker.ValidateSize(blockSize); err != nil {
				return err
			}

			if err := a.config.Validate(); err != nil {
				return err
			}

			if err := validateSourceDirectory(args[0], a.config.DataDir); err != nil {
				return err
			}

			h, err := hash.New(algorithm, bits)
			if err != nil {
				return err
			}

			if workers < 0 || workers > 256 || cacheEntries < 0 || cacheEntries > 1000000 {
				return fmt.Errorf("workers must be 0..256 and cache-entries 0..1000000")
			}

			if hashOnly {
				fmt.Fprintln(
					cmd.ErrOrStderr(),
					"WARNING: hash-only mode may restore incorrect data; intended for collision benchmarks",
				)
			}

			return a.withStore(cmd.Context(), func(s *dedup.Service, _ *mongodb.Repository, _ *fs.Store) error {
				s.CacheEntries = cacheEntries
				batch := dedup.NewID()
				start := time.Now()

				var files, size, newChunks, reusedChunks, newBytes, reusedBytes int64

				var lastID string

				err := source.Walk(cmd.Context(), args[0], opt, func(name string, r io.Reader) error {
					object, err := s.Upload(
						cmd.Context(),
						r,
						dedup.UploadOptions{
							BatchID:   batch,
							Name:      name,
							BlockSize: blockSize,
							Hasher:    h,
							HashOnly:  hashOnly,
							Workers:   workers,
						},
					)
					if err != nil {
						return fmt.Errorf("upload %s: %w", name, err)
					}

					files++
					size += object.Size
					newChunks += object.NewChunks
					reusedChunks += object.ReusedChunks
					newBytes += object.NewBytes
					reusedBytes += object.ReusedBytes
					lastID = object.ID
					if files%100 == 0 {
						fmt.Fprintf(cmd.ErrOrStderr(), "Uploaded %d files (%d bytes)\n", files, size)
					}

					return nil
				})
				if err != nil {
					return fmt.Errorf("batch %s stopped after %d complete files: %w", batch, files, err)
				}

				if files == 0 {
					return fmt.Errorf("no files selected; check source limits")
				}

				summary := map[string]any{
					"batch_id":          batch,
					"files":             files,
					"logical_bytes":     size,
					"seconds":           time.Since(start).Seconds(),
					"new_chunks":        newChunks,
					"reused_chunks":     reusedChunks,
					"new_bytes":         newBytes,
					"reused_bytes":      reusedBytes,
					"candidate_queries": s.CandidateQueries,
					"cache_hit_hashes":  s.CacheHits,
				}
				if size > 0 {
					summary["data_saving_percent"] = 100 * float64(reusedBytes) / float64(size)
				}

				if files == 1 {
					summary["object_id"] = lastID
				}

				return printJSON(cmd, summary)
			})
		},
	}
	cmd.Flags().IntVar(&blockSize, "block-size", 4096, "Block size in bytes (1..16777216)")
	cmd.Flags().StringVar(&algorithm, "hash", "sha256", "md5, sha256 or sha512")
	cmd.Flags().IntVar(
		&bits,
		"hash-bits",
		0,
		"Fingerprint bits; 0 means full hash (small values force benchmark collisions)",
	)
	cmd.Flags().BoolVar(
		&hashOnly,
		"unsafe-hash-only",
		false,
		"Skip byte comparison when fingerprints match",
	)
	cmd.Flags().IntVar(
		&workers,
		"workers",
		0,
		"Hash workers: 0=auto (up to 8), 1=sequential, maximum 256",
	)
	cmd.Flags().IntVar(
		&cacheEntries,
		"cache-entries",
		dedup.DefaultCacheEntries,
		"Cached chunk candidates (0 disables cache)",
	)
	sourceFlags(cmd, &opt)
	return cmd
}

func validateSourceDirectory(target, dataDir string) error {
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return nil
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}

	rel, err := filepath.Rel(abs, dataDir)
	if err != nil {
		return err
	}

	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))) {
		return fmt.Errorf(
			"source directory contains the block storage; choose a separate dataset directory",
		)
	}

	return nil
}

func sourceFlags(cmd *cobra.Command, opt *source.Options) {
	cmd.Flags().StringVar(&opt.Archive, "archive", "auto", "auto, none or tar.gz")
	cmd.Flags().IntVar(
		&opt.MaxFiles,
		"max-files",
		0,
		"Maximum files to upload (0 means unlimited)",
	)
	cmd.Flags().Int64Var(
		&opt.MaxBytes,
		"max-bytes",
		0,
		"Maximum total uncompressed bytes, selecting whole files (0 means unlimited)",
	)
}
