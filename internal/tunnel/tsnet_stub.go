//go:build !tsnet

package tunnel

import (
	"context"
	"errors"
)

// The no-tsnet build.
//
// Every symbol the embedded path exports has a twin here so the rest of the
// package compiles once, with no build tags leaking into callers. A desktop
// build keeps the CLI path in tailscale.go (the operator's own daemon already
// holds their identity); an Android build without the tag gets these stubs and
// the handler reports that Tailscale is not available in this build, which is
// the honest answer rather than a node silently failing to come up.

// The two serving modes, mirrored from the tsnet build so a caller can print
// one vocabulary in both builds.
const (
	FunnelModePublic  = "funnel"
	FunnelModeTailnet = "tailnet"
)

// EmbeddedFunnelMode is always "" here: nothing can be running.
func EmbeddedFunnelMode() string { return "" }

// ErrEmbeddedFunnelNotEnabled mirrors the tsnet build's sentinel so a caller
// can compare against one name in both builds.
var ErrEmbeddedFunnelNotEnabled = errors.New("tailscale funnel is not enabled on this tailnet")

// embeddedTailscaleBuildTag is the compile-time answer this build gives, read
// by the test that pins it against EmbeddedTailscaleAvailable.
const embeddedTailscaleBuildTag = false

// EmbeddedTailscaleAvailable is false here: this binary carries no userspace
// Tailscale node, so the only path is a `tailscale` binary on PATH.
func EmbeddedTailscaleAvailable() bool { return embeddedTailscaleBuildTag }

// StartEmbeddedFunnel always fails in this build.
func StartEmbeddedFunnel(
	_ context.Context,
	_ string,
	_ string,
	_ string,
	_ int,
	_ func(string, ...any),
) (string, func(), error) {
	return "", nil, errors.New("this build has no embedded tailscale (rebuild with the tsnet tag)")
}

// StopEmbeddedFunnel is a no-op in this build.
func StopEmbeddedFunnel() {}

// EmbeddedFunnelURL is always empty in this build.
func EmbeddedFunnelURL() string { return "" }
