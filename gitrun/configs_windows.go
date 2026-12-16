package gitrun

// keepsConfigs is false on Windows: its stat gives no change time, so a writer that keeps a file's
// size and sets its time back leaves its print as it was (go-files fileprint), and a kept read of
// a configuration that names no hook would stand over one that now names one.
const keepsConfigs = false
