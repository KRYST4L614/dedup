package config

import (
	"fmt"
	"path/filepath"
)

type Config struct {
	MongoURI string
	Database string
	DataDir  string
}

func Default() Config {
	return Config{
		MongoURI: "mongodb://localhost:27017/?replicaSet=rs0&directConnection=true",
		Database: "sabd",
		DataDir:  "data",
	}
}

func (c *Config) Validate() error {
	if c.MongoURI == "" || c.Database == "" || c.DataDir == "" {
		return fmt.Errorf("mongo URI, database and data directory must be nonempty")
	}

	abs, err := filepath.Abs(c.DataDir)
	if err != nil {
		return err
	}

	c.DataDir = abs
	return nil
}
