// Точка входа приложения: запускает CLI и обрабатывает завершение по Ctrl+C.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"dedup/internal/cli"
)

// main запускает корневую команду с отменяемым контекстом и сообщает об ошибке выполнения.
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if err := cli.NewRoot().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
