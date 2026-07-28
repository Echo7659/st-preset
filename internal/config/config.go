package config

import (
	"flag"
	"os"
	"path/filepath"
)

// Config 定义服务启动参数和持久化位置。
type Config struct {
	ListenAddress string
	DataDirectory string
}

// Load 读取环境变量和命令行参数，命令行参数优先。
func Load() Config {
	defaultAddress := valueOrDefault(os.Getenv("ST_PRESET_LISTEN"), "0.0.0.0:8080")
	defaultDataDirectory := valueOrDefault(os.Getenv("ST_PRESET_DATA"), "data")

	address := flag.String("listen", defaultAddress, "HTTP listen address")
	dataDirectory := flag.String("data", defaultDataDirectory, "data directory")
	flag.Parse()

	absoluteDataDirectory, err := filepath.Abs(*dataDirectory)
	if err != nil {
		absoluteDataDirectory = *dataDirectory
	}

	return Config{
		ListenAddress: *address,
		DataDirectory: absoluteDataDirectory,
	}
}

func valueOrDefault(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
