// Package buildrun runs a server's build command without a shell, into a
// staging path, and promotes the artifact only when the build succeeds,
// so the last good binary is never replaced by a broken one.
package buildrun
