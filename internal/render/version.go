package render

import (
	"fmt"
	"io"

	"github.com/phillarmonic/lspdev/internal/version"
)

// VersionJSON writes the version envelope.
func VersionJSON(w io.Writer, info version.Info) error {
	return SuccessJSON(w, "version", info)
}

// VersionHuman writes identity fields, one per line, matching mcpdev.
func VersionHuman(w io.Writer, info version.Info) error {
	_, err := fmt.Fprintf(w, "%s\ncommit %s\nbuild_time %s\nbuild_time_policy %s\nsnapshot_schema %d\n",
		info.Version, info.Commit, info.BuildTime, info.BuildTimePolicy, info.SnapshotSchema)
	return err
}
