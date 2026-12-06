package dedup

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
	ID        string `bson:"_id" json:"id"`
	Name      string `bson:"name" json:"name"`
	Size      int64  `bson:"size" json:"size"`
	Blocks    int64  `bson:"blocks" json:"blocks"`
	BlockSize int    `bson:"block_size" json:"block_size"`
	Algorithm string `bson:"algorithm" json:"algorithm"`
	SHA256    string `bson:"sha256" json:"sha256"`
}

type Page struct {
	ObjectID string   `bson:"object_id"`
	Number   int      `bson:"number"`
	Chunks   []string `bson:"chunks"`
}

type Stats struct {
	Objects         int64   `json:"objects"`
	LogicalBytes    int64   `json:"logical_bytes"`
	UniqueChunks    int64   `json:"unique_chunks"`
	ContainerBytes  int64   `json:"container_bytes"`
	DedupRatio      float64 `json:"dedup_ratio"`
	StorageRatio    float64 `json:"storage_ratio"`
	LiveUniqueBytes int64   `json:"live_unique_bytes"`
}
