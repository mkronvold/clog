package version

// Version is overwritten at build time with:
//
//	-ldflags "-X github.com/mkronvold/clog/internal/version.Version=1.2.3"
//
// Untagged local builds stay "dev" so update checks can tell them apart
// from a published GitHub Release.
var Version = "dev"

// Repo is the GitHub repository that publishes release assets.
const Repo = "mkronvold/clog"
