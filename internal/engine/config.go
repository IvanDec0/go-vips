package engine

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/IvanDec0/go-vips/internal/core"
)

var (
	configMu      sync.RWMutex
	currentConfig core.Config
	maxDimension  atomic.Int64
)

// Configure applies process-global tuning. The pure-Go engine uses the
// concurrency value only as an informational setting; libvips cache settings
// are accepted for API compatibility and retained in Configuration.
func Configure(cfg core.Config) error {
	if cfg.Concurrency < 0 || cfg.CacheMaxMem < 0 || cfg.CacheMaxOps < 0 || cfg.MaxDimension < 0 {
		return core.NewError("configure", "", core.ErrInvalidOption)
	}
	configMu.Lock()
	currentConfig = cfg
	configMu.Unlock()
	maxDimension.Store(int64(cfg.MaxDimension))
	return nil
}

// Configuration returns the last configuration passed to Configure.
func Configuration() core.Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return currentConfig
}

// DefaultConfig returns the zero configuration.
func DefaultConfig() core.Config { return core.Config{} }

// EffectiveConcurrency reports the configured worker concurrency, or the Go
// scheduler's GOMAXPROCS when no explicit concurrency is configured.
func EffectiveConcurrency() int {
	configMu.RLock()
	configured := currentConfig.Concurrency
	configMu.RUnlock()
	if configured > 0 {
		return configured
	}
	return runtime.GOMAXPROCS(0)
}

// SetMaxDimension caps requested output/area dimensions. Zero disables the cap.
func SetMaxDimension(limit int) {
	if limit < 0 {
		limit = 0
	}
	maxDimension.Store(int64(limit))
	configMu.Lock()
	currentConfig.MaxDimension = limit
	configMu.Unlock()
}

func maxDimensionLimit() int { return int(maxDimension.Load()) }

// Version returns the pure-Go engine version string.
func Version() string { return "go-vips 0.3.0 (pure Go)" }

// MajorVersion returns 0 for the pure-Go engine; there is no libvips version.
func MajorVersion() int { return 0 }

// MinorVersion returns 0 for the pure-Go engine.
func MinorVersion() int { return 0 }

// MicroVersion returns 0 for the pure-Go engine.
func MicroVersion() int { return 0 }

// MemoryStats reports Go heap statistics.
func MemoryStats() core.MemoryInfo {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return core.MemoryInfo{
		Memory:          int64(stats.Alloc),
		MemoryHighwater: int64(stats.HeapSys),
		Allocations:     int64(stats.Mallocs),
	}
}
