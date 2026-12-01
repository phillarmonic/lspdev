package buildrun

import "os"

// promote moves a finished build over the last good one. A rename within
// one directory is atomic, so a server started at the same moment sees
// the old binary or the new one, never half of either.
func promote(staging, final string) error {
	if staging == "" || final == "" {
		return nil
	}
	return os.Rename(staging, final)
}

// discard removes what a failed build left in the staging path.
func discard(staging string) {
	if staging != "" {
		_ = os.Remove(staging)
	}
}
