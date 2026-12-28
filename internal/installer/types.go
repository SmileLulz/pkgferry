package installer

type PackageType string

const (
	AppImage PackageType = "appimage"
	Binary   PackageType = "binary"
	Native   PackageType = "native"
	Bundle   PackageType = "bundle"
)
