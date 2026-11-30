package cli

import (
	"dedup/internal/dedup"
	"dedup/internal/storage/fs"
	"dedup/internal/storage/mongodb"
	"fmt"
	"github.com/spf13/cobra"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

func (a *app) statsCommand() *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Show logical size, physical blocks and MongoDB allocation",
		Args:  cobra.NoArgs,

		RunE: func(cmd *cobra.Command, _ []string) error {

			return a.withStore(cmd.Context(), func(_ *dedup.Service, repo *mongodb.Repository, store *fs.Store) error {
				size, err := store.Bytes()
				if err != nil {
					return err
				}

				stats, err := repo.Stats(cmd.Context(), size)
				if err != nil {
					return err
				}

				if jsonOutput {
					return printJSON(cmd, stats)
				}

				return printStats(cmd.OutOrStdout(), stats)
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output machine-readable JSON")
	return cmd
}

func printStats(output io.Writer, s dedup.Stats) error {
	w := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	rows := [][2]string{
		{"METRIC", "VALUE"},
		{"Objects", fmt.Sprint(s.Objects)},
		{"Block references", fmt.Sprint(s.ReferencedChunks)},
		{"Unique blocks (all)", fmt.Sprint(s.UniqueChunks)},
		{"Orphan blocks", fmt.Sprint(s.OrphanChunks)},
		{"Original data", humanBytes(s.LogicalBytes)},
		{"Unique data in use", humanBytes(s.LiveUniqueBytes)},
		{"Data avoided by deduplication", humanBytes(s.DataSavedBytes)},
		{"Data reduction", fmt.Sprintf("%.2f%%", s.DataSavingPercent)},
		{"Orphan data", humanBytes(s.OrphanBytes)},
		{"Binary containers", humanBytes(s.ContainerBytes)},
		{"MongoDB collections (allocated)", humanBytes(s.DatabaseBytes)},
		{"MongoDB indexes (allocated)", humanBytes(s.IndexBytes)},
		{"Metadata + indexes (allocated)", humanBytes(s.MetadataBytes)},
		{"Total storage (accounted)", humanBytes(s.TotalBytes)},
		{"Overall saving", fmt.Sprintf("%.2f%%", s.SavingPercent)},
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(w, "%s\t%s\n", row[0], row[1]); err != nil {
			return err
		}
	}

	return w.Flush()
}

func humanBytes(n int64) string {
	value := float64(n)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	i := 0
	for (value >= 1024 || value <= -1024) && i < len(units)-1 {
		value /= 1024
		i++
	}

	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}

	return fmt.Sprintf("%.2f %s (%d B)", value, units[i], n)
}

func (a *app) listCommand() *cobra.Command {
	var batch string

	var limit int64

	var jsonOutput bool

	cmd := &cobra.Command{Use: "list", Short: "List complete objects and their restore IDs", Args: cobra.NoArgs,

		RunE: func(cmd *cobra.Command, _ []string) error {
			if limit < 1 {
				return fmt.Errorf("limit must be positive")
			}

			return a.withStore(cmd.Context(), func(_ *dedup.Service, repo *mongodb.Repository, _ *fs.Store) error {
				objects, err := repo.List(cmd.Context(), batch, limit)
				if err != nil {
					return err
				}

				if jsonOutput {
					return printJSON(cmd, objects)
				}

				w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
				if _, err := fmt.Fprintln(w, "ID\tSIZE\tBLOCKS\tCREATED (UTC)\tNAME"); err != nil {
					return err
				}

				for _, o := range objects {

					name := strings.Map(func(r rune) rune {
						if r < 32 || r == 127 {
							return '?'
						}

						return r
					}, o.Name)
					if _, err := fmt.Fprintf(
						w,
						"%s\t%s\t%d\t%s\t%s\n",
						o.ID,
						humanBytes(o.Size),
						o.Blocks,
						o.CreatedAt.UTC().Format(time.DateTime),
						name,
					); err != nil {
						return err
					}
				}

				return w.Flush()
			})
		}}
	cmd.Flags().StringVar(&batch, "batch", "", "Filter by upload batch")
	cmd.Flags().Int64Var(&limit, "limit", 20, "Maximum objects to list")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output machine-readable JSON")
	return cmd
}
