package contract

import (
	"strconv"
	"strings"
)

// ProtocolHeader is sent by the companion on every API call.
// It is independent of the companion's release version.
const ProtocolHeader = "X-Sagalore-Protocol"

// ProtocolVersion is the wire protocol and the addon schema this build speaks.
// It is independent of the companion release version.
//
//	1 — companion from before the handshake. A missing header means this.
//	2 — handshake. The companion writes `protocol` into SagaloreData.lua.
//	3 — item and collect steps may set show_count = false. An addon still on
//	    2 shows an update notice instead of ignoring the flag and drawing the
//	    count suffix.
//
// MinProtocolVersion stays 1 so companions released before the handshake keep
// syncing. The accepted window is still min..current, which includes the
// current protocol and the previous one.
//
// The addon copy of this number is SagaloreObjectives.CODE_PROTOCOL.
const (
	ProtocolVersion    = 3
	MinProtocolVersion = 1
)

// ProtocolInfo is advertised on GET /v1/sync and on an upgrade response.
type ProtocolInfo struct {
	Version int `json:"version"`
	Min     int `json:"min"`
	Max     int `json:"max"`
}

// CurrentProtocol is what this server speaks and accepts.
func CurrentProtocol() ProtocolInfo {
	return ProtocolInfo{Version: ProtocolVersion, Min: MinProtocolVersion, Max: ProtocolVersion}
}

// NeedsUpdate reports whether a companion on client should tell the player
// to install a newer build. A zero Version is a server from before the
// handshake and does not ask for an update. A client inside min..max but
// below Version still syncs; the notice is how a feature such as
// show_count:false is not applied in silence.
func (info ProtocolInfo) NeedsUpdate(client int) bool {
	if info.Min > client {
		return true
	}
	return info.Version > client
}

// ProtocolCheck is the result of reading a companion protocol header.
type ProtocolCheck struct {
	Client  int
	OK      bool
	TooOld  bool
	TooNew  bool
	Invalid bool
}

// CheckProtocol reads X-Sagalore-Protocol.
// An empty header is protocol 1 so companions from before the handshake
// stay on the supported previous version. A non-integer is invalid.
func CheckProtocol(header string) ProtocolCheck {
	header = strings.TrimSpace(header)
	client := 1
	if header != "" {
		n, err := strconv.Atoi(header)
		if err != nil || n < 0 {
			return ProtocolCheck{Invalid: true}
		}
		client = n
	}
	info := CurrentProtocol()
	if client < info.Min {
		return ProtocolCheck{Client: client, TooOld: true}
	}
	if client > info.Max {
		return ProtocolCheck{Client: client, TooNew: true}
	}
	return ProtocolCheck{Client: client, OK: true}
}
