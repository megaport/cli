package output

// SetVerbosity sets the global verbosity level ("normal", "quiet", or "verbose").
func SetVerbosity(level string) {
	updateOutputConfig(func(c *OutputConfig) { c.Verbosity = level })
}

// IsQuiet returns true when quiet mode is active.
// In quiet mode, informational messages and spinners are suppressed.
func IsQuiet() bool {
	outputCfgMu.RLock()
	defer outputCfgMu.RUnlock()
	return outputCfg.Verbosity == "quiet"
}

// IsVerbose returns true when verbose mode is active.
func IsVerbose() bool {
	outputCfgMu.RLock()
	defer outputCfgMu.RUnlock()
	return outputCfg.Verbosity == "verbose"
}
