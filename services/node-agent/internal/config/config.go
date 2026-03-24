package config

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	NodeName         string
	NodeAddr         string
	CapacityMB       int
	WorkDir          string
	OrchestratorURL  string
	SharedSecret     string
	JavaPath         string
	PaperJarPath     string
	TemplateRoot     string
	PlotPluginJar    string
	PlotConsoleScript string
	OpenPlotConsole  bool
	MemoryMB         int
	HeartbeatEvery   time.Duration
	ClaimEvery       time.Duration
	PortBase         int
	PortMax          int
}

func Load() Config {
	repoRoot := detectRepoRoot()
	return Config{
		NodeName:        readString("DCS_NODE_NAME", "local-node"),
		NodeAddr:        readString("DCS_NODE_ADDR", "http://localhost:8090"),
		CapacityMB:      readInt("DCS_NODE_CAPACITY_MB", 8192),
		WorkDir:         resolvePath(repoRoot, readString("DCS_NODE_WORK_DIR", "./runtime/node-local")),
		OrchestratorURL: readString("DCS_ORCHESTRATOR_URL", "http://localhost:8080"),
		SharedSecret:    readString("DCS_NODE_SHARED_SECRET", "change-me"),
		JavaPath:        resolvePath(repoRoot, readString("DCS_JAVA_PATH", "java")),
		PaperJarPath:    resolvePath(repoRoot, readString("DCS_PAPER_JAR_PATH", "")),
		TemplateRoot:    resolvePath(repoRoot, readString("DCS_TEMPLATE_ROOT", "./templates/plots")),
		PlotPluginJar:   resolvePath(repoRoot, readString("DCS_PLOT_PLUGIN_JAR", "")),
		PlotConsoleScript: resolvePath(repoRoot, readString("DCS_PLOT_CONSOLE_SCRIPT", "./scripts/plot-console.ps1")),
		OpenPlotConsole: readBool("DCS_NODE_OPEN_PLOT_CONSOLE", goruntime.GOOS == "windows"),
		MemoryMB:        readInt("DCS_PLOT_SERVER_MEMORY_MB", 512),
		HeartbeatEvery:  time.Duration(readInt("DCS_NODE_HEARTBEAT_SECONDS", 10)) * time.Second,
		ClaimEvery:      time.Duration(readInt("DCS_NODE_CLAIM_SECONDS", 3)) * time.Second,
		PortBase:        readInt("DCS_NODE_PORT_BASE", 25580),
		PortMax:         readInt("DCS_NODE_PORT_MAX", 25680),
	}
}

func readString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func readInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func readBool(key string, fallback bool) bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	return value == "1" || value == "true" || value == "yes" || value == "on"
}

func detectRepoRoot() string {
	workingDir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return filepath.Clean(filepath.Join(workingDir, "..", ".."))
}

func resolvePath(base string, value string) string {
	if value == "" {
		return ""
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	if value == "java" {
		return value
	}
	return filepath.Clean(filepath.Join(base, value))
}
