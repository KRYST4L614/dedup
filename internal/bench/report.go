// Модель результата прогона и его представление в терминале. Печатает таблицы
// производительности, ошибок восстановления и расхода места.
package bench

import (
	"fmt"
	"io"
	"text/tabwriter"

	"dedup/internal/dedup"
)

type Result struct {
	Mode         string
	RunID        string
	Repeat       int
	Hash         string
	HashBits     int
	BlockSize    int
	Files        int64
	LogicalBytes int64
	WriteSeconds float64
	ReadSeconds  float64
	ErrorFiles   int64
	Stats        dedup.Stats
	Workers      int
	CacheEntries int
}

// PrintResults выводит результаты прогонов в две таблицы: скорость обработки и использование
// хранилища.
func PrintResults(output io.Writer, results []Result) error {
	if len(results) == 0 {
		return nil
	}

	if _, err := fmt.Fprintln(output, "PERFORMANCE"); err != nil {
		return err
	}

	w := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	header := "RUN\tMODE\tHASH\tBLOCK (B)\tFILES\tINPUT (B)\tWRITE (s)\tREAD (s)\t" +
		"WRITE (MiB/s)\tREAD (MiB/s)\tERROR FILES\tERRORS (%)"
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}

	for _, r := range results {
		mode, hash, block := r.labels()

		var errorPercent float64

		if r.Files > 0 {
			errorPercent = 100 * float64(r.ErrorFiles) / float64(r.Files)
		}

		if _, err := fmt.Fprintf(
			w,
			"%d\t%s\t%s\t%s\t%d\t%d\t%.4f\t%.4f\t%.2f\t%.2f\t%d\t%.2f\n",
			r.Repeat,
			mode,
			hash,
			block,
			r.Files,
			r.LogicalBytes,
			r.WriteSeconds,
			r.ReadSeconds,
			rate(r.LogicalBytes, r.WriteSeconds),
			rate(r.LogicalBytes, r.ReadSeconds),
			r.ErrorFiles,
			errorPercent,
		); err != nil {
			return err
		}
	}

	if err := w.Flush(); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(output, "\nSTORAGE"); err != nil {
		return err
	}

	w = tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	header = "RUN\tMODE\tHASH\tBLOCK (B)\tUNIQUE BLOCKS\tUNIQUE DATA (B)\tCONTAINERS (B)\t" +
		"MONGO (B)\tINDEXES (B)\tTOTAL (B)\tDATA REDUCTION (%)\tOVERALL SAVING (%)"
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}

	for _, r := range results {
		mode, hash, block := r.labels()
		uniqueBlocks := fmt.Sprint(r.Stats.UniqueChunks)
		if r.Mode == "baseline" {
			uniqueBlocks = "-"
		}

		if _, err := fmt.Fprintf(
			w,
			"%d\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%.2f\t%.2f\n",
			r.Repeat,
			mode,
			hash,
			block,
			uniqueBlocks,
			r.Stats.UniqueBytes,
			r.Stats.ContainerBytes,
			r.Stats.DatabaseBytes,
			r.Stats.IndexBytes,
			r.Stats.TotalBytes,
			r.Stats.DataSavingPercent,
			r.Stats.SavingPercent,
		); err != nil {
			return err
		}
	}

	return w.Flush()
}

// labels подготавливает подписи режима, хеша и размера блока для строк отчёта.
func (r Result) labels() (mode, hash, block string) {
	if r.Mode == "baseline" {
		return "baseline", "-", "-"
	}

	mode = "dedup"
	return mode, fmt.Sprintf("%s:%d", r.Hash, r.HashBits), fmt.Sprint(r.BlockSize)
}

// rate переводит объём и длительность операции в МиБ/с, возвращая ноль при нулевом времени.
func rate(size int64, seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}

	return float64(size) / 1048576 / seconds
}
