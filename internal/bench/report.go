package bench

import (
	"fmt"
	"io"
	"text/tabwriter"

	"dedup/internal/dedup"
)

type Result struct {
	Mode                 string
	Repeat               int
	Hash                 string
	BlockSize            int
	Files                int64
	LogicalBytes         int64
	WriteSeconds         float64
	ReadSeconds          float64
	Stats                dedup.Stats
	StorageSavingPercent float64
}

func PrintResults(output io.Writer, results []Result) error {
	if len(results) == 0 {
		return nil
	}

	w := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	header := "RUN\tMODE\tHASH\tBLOCK (B)\tINPUT (B)\tWRITE (MiB/s)\tREAD (MiB/s)\t" +
		"DATA REDUCTION (%)\tDATA REDUCTION WITH META (%)"
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}

	for _, r := range results {
		hash, block := r.Hash, fmt.Sprint(r.BlockSize)
		if r.Mode == "undedup" {
			hash, block = "-", "-"
		}

		if _, err := fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%d\t%.2f\t%.2f\t%.2f\t%.2f\n",
			r.Repeat, r.Mode, hash, block, r.LogicalBytes,
			rate(r.LogicalBytes, r.WriteSeconds), rate(r.LogicalBytes, r.ReadSeconds),
			r.Stats.DataSavingPercent, r.StorageSavingPercent); err != nil {
			return err
		}
	}

	return w.Flush()
}

func rate(size int64, seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}

	return float64(size) / 1048576 / seconds
}
