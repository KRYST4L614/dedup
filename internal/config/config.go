package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Config struct {
	MongoURI          string
	Database          string
	DataDir           string
	KernelURLTemplate string
	KernelVersion     string
}

func Default() Config {
	return Config{
		MongoURI: env("SABD_MONGO_URI", "mongodb://localhost:27017/?replicaSet=rs0&directConnection=true"),
		Database: env("SABD_DATABASE", "sabd"),
		DataDir:  env("SABD_DATA_DIR", "data"),
		KernelURLTemplate: env(
			"SABD_KERNEL_URL_TEMPLATE",
			"https://www.kernel.org/pub/linux/kernel/v6.x/linux-{version}.tar.gz",
		),
		KernelVersion: "6.6.1",
	}
}

func (c Config) KernelURL() (string, error) {
	if !regexp.MustCompile(`^6\.[0-9]+(\.[0-9]+)?$`).MatchString(c.KernelVersion) {
		return "", fmt.Errorf("configured kernel version must be a Linux 6.x release, for example 6.6.1")
	}

	if strings.Count(c.KernelURLTemplate, "{version}") != 1 {
		return "", fmt.Errorf("kernel URL template must contain exactly one {version} placeholder")
	}

	return strings.Replace(c.KernelURLTemplate, "{version}", c.KernelVersion, 1), nil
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

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
