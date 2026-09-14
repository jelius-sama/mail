package util

import "fmt"

// ParseInt64ToSemVer converts a raw hex-encoded int64 version into a "Major.Minor.Patch" string.
// It assumes the standard 1-byte (8-bit) per component layout (0x00MMNNPP).
func ParseInt64ToSemVer(version int64) string {
    // Masking with 0xFF isolates the lowest 8 bits (1 byte)
    major := (version >> 16) & 0xFF
    minor := (version >> 8) & 0xFF
    patch := version & 0xFF

    return fmt.Sprintf("%d.%d.%d", major, minor, patch)
}

