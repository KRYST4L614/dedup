// Общие модели блока, исходного файла, страницы ссылок и статистики. Связывают сервис
// дедупликации, CLI и реализации хранения метаданных.
package dedup

import "time"

type Chunk struct {
	ID        string `bson:"_id" json:"id"`
	Algorithm string `bson:"algorithm" json:"algorithm"`
	Hash      string `bson:"hash" json:"hash"`
	File      string `bson:"file" json:"file"`
	Offset    int64  `bson:"offset" json:"offset"`
	Size      int    `bson:"size" json:"size"`
	RefCount  int64  `bson:"ref_count" json:"ref_count"`
}

type Object struct {
	ID           string    `bson:"_id" json:"id"`
	BatchID      string    `bson:"batch_id" json:"batch_id"`
	Name         string    `bson:"name" json:"name"`
	State        string    `bson:"state" json:"state"`
	Size         int64     `bson:"size" json:"size"`
	Blocks       int64     `bson:"blocks" json:"blocks"`
	BlockSize    int       `bson:"block_size" json:"block_size"`
	Algorithm    string    `bson:"algorithm" json:"algorithm"`
	SHA256       string    `bson:"sha256" json:"sha256"`
	CreatedAt    time.Time `bson:"created_at" json:"created_at"`
	NewChunks    int64     `bson:"new_chunks,omitempty" json:"new_chunks"`
	ReusedChunks int64     `bson:"reused_chunks,omitempty" json:"reused_chunks"`
	NewBytes     int64     `bson:"new_bytes,omitempty" json:"new_bytes"`
	ReusedBytes  int64     `bson:"reused_bytes,omitempty" json:"reused_bytes"`
}

type Page struct {
	ObjectID string   `bson:"object_id"`
	Number   int      `bson:"number"`
	Chunks   []string `bson:"chunks"`
}

type Stats struct {
	Objects           int64   `json:"objects"`
	LogicalBytes      int64   `json:"logical_bytes"`
	ReferencedChunks  int64   `json:"referenced_chunks"`
	UniqueChunks      int64   `json:"unique_chunks"`
	UniqueBytes       int64   `json:"unique_bytes"`
	OrphanChunks      int64   `json:"orphan_chunks"`
	ContainerBytes    int64   `json:"container_bytes"`
	DatabaseBytes     int64   `json:"database_bytes"`
	IndexBytes        int64   `json:"index_bytes"`
	TotalBytes        int64   `json:"total_bytes"`
	SavingPercent     float64 `json:"saving_percent"`
	DataSavedBytes    int64   `json:"data_saved_bytes"`
	DataSavingPercent float64 `json:"data_saving_percent"`
	MetadataBytes     int64   `json:"metadata_bytes"`
	LiveUniqueBytes   int64   `json:"live_unique_bytes"`
	OrphanBytes       int64   `json:"orphan_bytes"`
}
