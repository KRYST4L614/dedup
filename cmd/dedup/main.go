// Точка входа CLI: запускает команду и обрабатывает прерывание и ошибки.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"dedup/internal/cli"
)

// main запускает CLI с отменой по Ctrl+C и завершает процесс с кодом ошибки при сбое.
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if err := cli.NewRoot().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
