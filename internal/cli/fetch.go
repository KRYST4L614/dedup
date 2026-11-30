package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sabd/internal/source"

	"github.com/spf13/cobra"
)

func (a *app) fetchCommand() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "fetch",
		Short: "Download a fixed Linux 6.x release from kernel.org into the local cache",
		Args:  cobra.NoArgs,

		RunE: func(cmd *cobra.Command, _ []string) error {
			address, err := a.config.KernelURL()
			if err != nil {
				return err
			}

			if output == "" {
				output = filepath.Join("cache", "linux-"+a.config.KernelVersion+".tar.gz")
			}

			if _, err := os.Stat(output); err == nil {
				return fmt.Errorf("output already exists: %s", output)
			} else if !os.IsNotExist(err) {
				return err
			}

			body, err := source.OpenHTTP(cmd.Context(), address)
			if err != nil {
				return err
			}

			defer body.Close()

			f, err := createOutput(output + ".part")
			if err != nil {
				return err
			}

			defer func() { _ = f.Close(); _ = os.Remove(output + ".part") }()

			checksum := sha256.New()
			n, err := io.Copy(io.MultiWriter(f, checksum), body)
			if err != nil {
				return err
			}

			if err := f.Sync(); err != nil {
				return err
			}

			if err := f.Close(); err != nil {
				return err
			}

			if err := os.Link(output+".part", output); err != nil {
				return err
			}

			return printJSON(
				cmd,
				map[string]any{
					"url":    address,
					"output": output,
					"bytes":  n,
					"sha256": hex.EncodeToString(checksum.Sum(nil)),
				},
			)
		},
	}
	cmd.Flags().StringVarP(
		&output,
		"output",
		"o",
		"",
		"Output archive (default cache/linux-"+a.config.KernelVersion+".tar.gz)",
	)
	return cmd
}
