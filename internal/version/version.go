package version

var Version = "dev"

func UserAgent() string {
	return "pkgferry/" + Version
}
