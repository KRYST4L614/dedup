package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dedup/internal/chunker"
	"dedup/internal/dedup"
	"dedup/internal/hash"
	"dedup/internal/source"
	"dedup/internal/storage/fs"
	"dedup/internal/storage/mongodb"

	"github.com/spf13/cobra"
)

func (a *app) uploadCommand() *cobra.Command {

	var blockSize int

	var algorithm string

	var opt source.Options

	cmd := &cobra.Command{
		Use:   "upload <path>",
		Short: "Upload a local file, directory or tar.gz archive",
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

			h, err := hash.New(algorithm)
			if err != nil {
				return err
			}

			return a.withStore(cmd.Context(), func(s *dedup.Service, _ *mongodb.Repository, _ *fs.Store) error {
				start := time.Now()

				var files, size int64

				var lastID string

				err := source.Walk(cmd.Context(), args[0], opt, func(name string, r io.Reader) error {
					object, err := s.Upload(
						cmd.Context(),
						r,
						dedup.UploadOptions{
							Name:      name,
							BlockSize: blockSize,
							Hasher:    h,
						},
					)
					if err != nil {
						return fmt.Errorf("upload %s: %w", name, err)
					}

					files++
					size += object.Size
					lastID = object.ID
					if files%100 == 0 {
						fmt.Fprintf(cmd.ErrOrStderr(), "Uploaded %d files (%d bytes)\n", files, size)
					}

					return nil
				})
				if err != nil {
					return fmt.Errorf("upload stopped after %d files: %w", files, err)
				}

				if files == 0 {
					return fmt.Errorf("no files selected; check source limits")
				}

				summary := map[string]any{
					"files":         files,
					"logical_bytes": size,
					"seconds":       time.Since(start).Seconds(),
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
	sourceFlags(cmd, &opt)
	return cmd
}

func validateSourceDirectory(target, dataDir string) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}

	if !info.IsDir() {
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
