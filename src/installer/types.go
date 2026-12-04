// Package installer contains shared installer definitions.
package installer

// PackageType identifies an installation backend.
type PackageType string

const (
	AppImage PackageType = "appimage"
	Binary   PackageType = "binary"
	Native   PackageType = "native"
)
