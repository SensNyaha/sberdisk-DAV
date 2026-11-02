package chunkmerge

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"time"
)

// MaxAuthorizedTorrentPeerSessionBytes is a hard cap for a single explicit
// peer session. It is NOT a monthly traffic cap or cloud write approval.
const MaxAuthorizedTorrentPeerSessionBytes int64 = 1 << 20
const AuthorizedTorrentPeerDialTimeout = 5 * time.Second

// ValidateAuthorizedTorrentPeerAddress enforces an EXACT user-provided IP
// match. No hostnames/DNS, CIDR wildcard, IPv4-mapped IPv6, zones, or
// unspecified/multicast/link-local destinations may be used.
// Explicit approval is separate from -approve-cloud-writes.
func ValidateAuthorizedTorrentPeerAddress(address, allowedIP string, approve bool) (string, error) {
	if !approve {
		return "", ErrInvalid
	}
	target, err := netip.ParseAddrPort(address)
	if err != nil || !target.IsValid() || target.Port() == 0 {
		return "", ErrInvalid
	}
	addr := target.Addr()
	allowed, err := netip.ParseAddr(allowedIP)
	if err != nil || !allowed.IsValid() || allowed != addr ||
		addr.Is4In6() || addr.Zone() != "" ||
		addr.IsUnspecified() || addr.IsMulticast() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || !(addr.IsGlobalUnicast() || addr.IsLoopback()) {
		return "", ErrInvalid
	}
	return net.JoinHostPort(addr.String(), strconv.Itoa(int(target.Port()))), nil
}

// DialAuthorizedTorrentPeer establishes ONE TCP connection only after
// explicit approval to a literal pinned IP:port. Caller owns Close.
// All networking is isolated from SberDisk credentials and mutations.
func DialAuthorizedTorrentPeer(ctx context.Context, address, allowedIP string,
	approve bool) (net.Conn, error) {
	dest, err := ValidateAuthorizedTorrentPeerAddress(address, allowedIP, approve)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: AuthorizedTorrentPeerDialTimeout, KeepAlive: 0}
	return dialer.DialContext(ctx, "tcp", dest)
}

func validateAuthorizedTorrentSessionBytes(conf TorrentPeerSessionConfig) error {
	if err := validateTorrentPeerSessionConfig(conf); err != nil {
		return err
	}
	if int64(conf.MaxRequests)*conf.RequestBytes > MaxAuthorizedTorrentPeerSessionBytes {
		return ErrInvalid
	}
	return nil
}

// ConnectTorrentV1SinglePeer and its multifile variant are the opt-in
// dial-and-session adapters. Neither discovers peers, contacts trackers,
// or uploads any data to the SberDisk API.
func ConnectTorrentV1SinglePeer(ctx context.Context, endpoint, allowedIP string,
	approve bool, meta TorrentV1SingleFile, stageDir, subslotDir string,
	conf TorrentPeerSessionConfig) (TorrentPeerSessionResult, error) {
	if err := validateAuthorizedTorrentSessionBytes(conf); err != nil {
		return TorrentPeerSessionResult{}, err
	}
	if _, err := ValidateAuthorizedTorrentPeerAddress(endpoint, allowedIP, approve); err != nil {
		return TorrentPeerSessionResult{}, err
	}
	ref, err := torrentSingleReceiptExpected(meta, conf.PieceIndex)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	_, remaining, err := planTorrentSubslotMissing(ctx, ref, stageDir, subslotDir, conf)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	if remaining == 0 {
		return RunTorrentV1SinglePeerSession(ctx, nil, meta, stageDir, subslotDir, conf)
	}
	conn, err := DialAuthorizedTorrentPeer(ctx, endpoint, allowedIP, approve)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	defer conn.Close()
	return RunTorrentV1SinglePeerSession(ctx, conn, meta, stageDir, subslotDir, conf)
}
func ConnectTorrentV1MultiPeer(ctx context.Context, endpoint, allowedIP string,
	approve bool, meta TorrentV1MultiFile, stageDir, subslotDir string,
	conf TorrentPeerSessionConfig) (TorrentPeerSessionResult, error) {
	if err := validateAuthorizedTorrentSessionBytes(conf); err != nil {
		return TorrentPeerSessionResult{}, err
	}
	if _, err := ValidateAuthorizedTorrentPeerAddress(endpoint, allowedIP, approve); err != nil {
		return TorrentPeerSessionResult{}, err
	}
	ref, err := torrentMultiReceiptExpected(meta, conf.PieceIndex)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	_, remaining, err := planTorrentSubslotMissing(ctx, ref, stageDir, subslotDir, conf)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	if remaining == 0 {
		return RunTorrentV1MultiPeerSession(ctx, nil, meta, stageDir, subslotDir, conf)
	}
	conn, err := DialAuthorizedTorrentPeer(ctx, endpoint, allowedIP, approve)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	defer conn.Close()
	return RunTorrentV1MultiPeerSession(ctx, conn, meta, stageDir, subslotDir, conf)
}
