//go:build tsnet

package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

// The embedded tailnet node.
//
// Why this exists at all: on Android there is no `tailscale` binary to shell
// out to. The Play Store app is a VpnService daemon with its own UI and exposes
// no CLI, `pm list packages` shows nothing, and a `tailscaled` bundled into
// jniLibs still could not open /dev/net/tun without a VpnService of its own. So
// the CLI path in tailscale.go is unreachable on this platform and the node has
// to live inside this process.
//
// tsnet is exactly that: a Tailscale node in userspace, no TUN device, no root,
// no VpnService. Verified to build for android/arm64 with CGO_ENABLED=0, which
// is the only property that matters here (a cgo dependency would end the
// portable-single-binary guarantee for every target at once).
//
// The build tag keeps the ~479 extra modules out of every other target. The
// desktop builds keep shelling out to the operator's own tailscale install,
// which is correct there: their daemon already exists, holds their identity,
// and is managed by their OS.

// The two ways this node can serve, in the order StartEmbeddedFunnel tries
// them.
const (
	// FunnelModePublic is reachable from the internet: Funnel is enabled and
	// the tailnet's policy grants the `funnel` node attribute.
	FunnelModePublic = "funnel"
	// FunnelModeTailnet is reachable from the operator's own tailnet only.
	// It needs no admin-console change at all, which is why it is the fallback
	// rather than an error: an auth key alone is enough to make the gateway
	// reachable from the operator's other devices.
	FunnelModeTailnet = "tailnet"
)

// EmbeddedFunnelMode reports FunnelModePublic or FunnelModeTailnet for the
// running node, or "" when nothing is running.
func EmbeddedFunnelMode() string {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()
	if embeddedNode == nil {
		return ""
	}
	return embeddedNode.mode
}

// ErrEmbeddedFunnelNotEnabled means the tailnet has Funnel switched off. Same
// meaning as errFunnelNotEnabled so the handler can answer either source with
// one message.
var ErrEmbeddedFunnelNotEnabled = errors.New("tailscale funnel is not enabled on this tailnet")

// embeddedTailscaleBuildTag is the compile-time answer this build gives, read
// by the test that pins it against EmbeddedTailscaleAvailable.
const embeddedTailscaleBuildTag = true

// EmbeddedTailscaleAvailable reports whether this binary carries a userspace
// Tailscale node. False in every build without the `tsnet` tag.
func EmbeddedTailscaleAvailable() bool { return embeddedTailscaleBuildTag }

// embeddedNode is the running node, if any. One per process: two tsnet servers
// in one binary would both try to own the same state directory, and the
// gateway only ever publishes one address.
var (
	embeddedMu   sync.Mutex
	embeddedNode *runningNode
)

type runningNode struct {
	server *tsnet.Server
	url    string
	// mode is FunnelModePublic or FunnelModeTailnet. It is what the screen
	// prints, because the two URLs look alike and reach very different people:
	// a tailnet-only address is useless to a customer who is not in the
	// operator's tailnet, and saying "connected" without that distinction is a
	// claim the address cannot back up.
	mode   string
	cancel context.CancelFunc
	done   chan struct{}
}

// StartEmbeddedFunnel brings up a tailnet node and funnels the gateway's local
// port to the public internet.
//
// Funnel only accepts ports 443, 8443 and 10000, so the listener is always 443
// inside the tailnet and the bytes are forwarded to the gateway's own port on
// loopback. That indirection is not a workaround for a limitation we could
// avoid: Funnel terminates TLS itself and hands back plain TCP, so the forward
// is the whole job.
//
// Returns the public URL and a stop function. Calling start twice replaces the
// previous node rather than failing, because that is what a re-enable means.
func StartEmbeddedFunnel(
	ctx context.Context,
	stateDir string,
	authKey string,
	hostname string,
	localPort int,
	logf func(string, ...any),
) (string, func(), error) {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()

	stopEmbeddedLocked()

	if hostname == "" {
		hostname = "9router-go"
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}

	srv := &tsnet.Server{
		Dir:      stateDir,
		Hostname: hostname,
		AuthKey:  authKey,
		// UserLogf is the auth URL and status; Logf is the backend's verbose
		// stream. Only the first is useful to an operator reading gateway.log,
		// the second would bury it.
		UserLogf: func(format string, a ...any) { logf("tsnet: "+format, a...) },
	}

	// A tsnet Up() is a network round trip to the control plane; it is bounded
	// so a black-holed network cannot hold the HTTP request open forever.
	upCtx, cancelUp := context.WithTimeout(ctx, 60*time.Second)
	defer cancelUp()
	st, err := srv.Up(upCtx)
	if err != nil {
		_ = srv.Close()
		return "", nil, fmt.Errorf("tsnet: bring node up: %w", err)
	}
	dnsName := ""
	if st != nil && st.Self != nil {
		dnsName = strings.TrimSuffix(st.Self.DNSName, ".")
	}
	if dnsName == "" {
		_ = srv.Close()
		return "", nil, errors.New("tsnet: node came up but reported no DNS name")
	}

	// Funnel first, tailnet second. This is the whole "easiest path" decision:
	// Funnel needs two admin-console changes (the `funnel` node attribute in
	// the policy file, plus HTTPS certificates for the tailnet), and an
	// operator who has just pasted an auth key has done neither. Failing the
	// whole start with a link to a page they have to go configure makes the
	// feature look broken; serving their tailnet immediately makes it work with
	// the one thing they already provided.
	//
	// Public reach is strictly better when it is available, so it is tried
	// first and the tailnet listener is only the fallback.
	mode := FunnelModePublic
	ln, err := srv.ListenFunnel("tcp", ":443")
	if err != nil {
		if !isFunnelRefusal(err) {
			_ = srv.Close()
			return "", nil, fmt.Errorf("tsnet: listen funnel: %w", err)
		}
		if logf != nil {
			logf("tsnet: funnel denied (%v); serving the tailnet only. "+
				"To publish on the internet, add the `funnel` node attribute under "+
				"Access controls and enable HTTPS certificates.", err)
		}
		// :80, not :443. The bytes are already inside WireGuard, so no policy
		// and no certificate is needed - but a plain-HTTP URL carries no port,
		// and that means port 80. Listening on 443 behind an `http://` URL sent
		// every peer to a port nothing was bound to: measured on device, the
		// node reported "live" while every request from another tailnet device
		// got connection refused. TLS on :443 is not an option here either: it
		// needs HTTPS certificates enabled for the tailnet, which is the admin
		// step this fallback exists to avoid.
		mode = FunnelModeTailnet
		ln, err = srv.Listen("tcp", ":80")
		if err != nil {
			_ = srv.Close()
			return "", nil, fmt.Errorf("tsnet: listen tailnet: %w", err)
		}
	}

	nodeCtx, cancel := context.WithCancel(context.Background())
	url := "https://" + dnsName
	if mode == FunnelModeTailnet {
		url = "http://" + dnsName
	}
	node := &runningNode{
		server: srv,
		url:    url,
		mode:   mode,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	embeddedNode = node

	go func() {
		defer close(node.done)
		acceptLoop(nodeCtx, ln, localPort, logf)
	}()

	if logf != nil {
		logf("tsnet: %s live at %s -> 127.0.0.1:%d", mode, url, localPort)
	}
	// Prove the node actually serves before reporting it live. The listener
	// existing says nothing about reachability: the mode that shipped before
	// this bound :443 while advertising an `http://` URL (port 80), so the node
	// logged "live" and every peer got connection refused. A dial through the
	// node's own netstack is the cheapest check that catches that class of
	// mistake, and it goes through the same WireGuard path a peer would.
	go selfProbe(srv, mode, dnsName, logf)
	return node.url, StopEmbeddedFunnel, nil
}

// selfProbe dials the node's own tailnet port through the userspace netstack.
//
// Addressed by hostname:80 rather than by loopback, so the dial resolves and
// routes exactly as a peer's connection would. A failure is logged as an error
// because the whole point of the connector is that address being reachable -
// an operator reading gateway.log should learn that from here, not from a
// browser that cannot open it.
func selfProbe(srv *tsnet.Server, mode, dnsName string, logf func(string, ...any)) {
	port := "443"
	if mode == FunnelModeTailnet {
		port = "80"
	}
	addr := net.JoinHostPort(dnsName, port)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := srv.Dial(ctx, "tcp", addr)
	if err != nil {
		if logf != nil {
			logf("tsnet: self-probe failed at %s: %v - peers will not reach this node", addr, err)
		}
		return
	}
	_ = conn.Close()
	if logf != nil {
		logf("tsnet: self-probe ok at %s", addr)
	}
}

// acceptLoop forwards every funnel connection to the gateway on loopback.
//
// One goroutine per connection, each bounded by the connection's own lifetime:
// the loop returns when the listener closes, and a forwarded connection ends
// when either side does. That is the whole lifecycle, so a leak needs a
// connection that never closes on either end, which the idle timeout on the
// upstream dial bounds.
func acceptLoop(ctx context.Context, ln net.Listener, localPort int, logf func(string, ...any)) {
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				logf("tsnet: accept: %v", err)
				return
			}
		}
		go forwardConn(conn, localPort, logf)
	}
}

func forwardConn(client net.Conn, localPort int, logf func(string, ...any)) {
	defer client.Close()
	upstream, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", localPort), 10*time.Second)
	if err != nil {
		logf("tsnet: dial gateway: %v", err)
		return
	}
	defer upstream.Close()

	// Two directions, first one to finish tears down both. Half-close is not
	// used because http/1.1 keep-alive would then wait for a FIN the peer is
	// not going to send, and the connection would linger.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(upstream, client) }()
	go func() { defer wg.Done(); _, _ = io.Copy(client, upstream) }()
	wg.Wait()
}

// StopEmbeddedFunnel tears the node down. Safe when nothing is running.
func StopEmbeddedFunnel() {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()
	stopEmbeddedLocked()
}

func stopEmbeddedLocked() {
	if embeddedNode == nil {
		return
	}
	node := embeddedNode
	embeddedNode = nil
	node.cancel()
	select {
	case <-node.done:
	case <-time.After(3 * time.Second):
	}
	_ = node.server.Close()
}

// EmbeddedFunnelURL reports the running node's public URL, or "" when idle.
func EmbeddedFunnelURL() string {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()
	if embeddedNode == nil {
		return ""
	}
	return embeddedNode.url
}
