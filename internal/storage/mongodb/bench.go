// Удаление временной базы, созданной для отдельного прогона bench. Проверяет имя перед очисткой,
// чтобы не затронуть рабочее хранилище.
package mongodb

import (
	"context"
	"fmt"
	"regexp"
)

// DropBench удаляет текущую базу только при совпадении имени с шаблоном временной базы bench.
func (r *Repository) DropBench(ctx context.Context, name string) error {
	if name != r.db.Name() || !regexp.MustCompile(`^.+_bench_[0-9a-f]{16}$`).MatchString(name) {
		return fmt.Errorf("refusing to drop a non-bench database")
	}

	return r.db.Drop(ctx)
}
