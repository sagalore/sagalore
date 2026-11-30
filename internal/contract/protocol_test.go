package contract

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestCheckProtocolAcceptsCurrentAndPrevious(t *testing.T) {
	info := CurrentProtocol()
	if info.Version != ProtocolVersion || info.Max != ProtocolVersion || info.Min != MinProtocolVersion {
		t.Fatalf("%+v", info)
	}
	// The window always includes N and N-1. It may start lower so a missing
	// header (protocol 1, the pre-handshake companion) keeps working.
	if info.Version > 1 && (info.Min > info.Version-1 || info.Min < 1) {
		t.Fatalf("server should accept N and N-1, got %+v", info)
	}
	missing := CheckProtocol("")
	if !missing.OK || missing.Client != 1 {
		t.Fatalf("missing header: %+v", missing)
	}
	for n := info.Min; n <= info.Version; n++ {
		h := strconv.Itoa(n)
		got := CheckProtocol(h)
		if !got.OK || got.TooOld || got.TooNew || got.Invalid || got.Client != n {
			t.Fatalf("header %q: %+v", h, got)
		}
	}
	old := CheckProtocol("0")
	if old.OK || !old.TooOld || old.Client != 0 {
		t.Fatalf("below min: %+v", old)
	}
	newer := CheckProtocol(strconv.Itoa(info.Version + 1))
	if newer.OK || !newer.TooNew || newer.Client != info.Version+1 {
		t.Fatalf("above max: %+v", newer)
	}
	bad := CheckProtocol("nope")
	if !bad.Invalid || bad.OK {
		t.Fatalf("invalid: %+v", bad)
	}
	if info.NeedsUpdate(ProtocolVersion) {
		t.Fatal("this build matches the server")
	}
	if info.Version > 1 && !info.NeedsUpdate(ProtocolVersion-1) {
		t.Fatal("previous protocol is inside the window but behind the schema")
	}
	if (ProtocolInfo{}).NeedsUpdate(1) {
		t.Fatal("a server that does not advertise a protocol is not an upgrade")
	}
}

func TestAddonProtocolMatchesContract(t *testing.T) {
	raw, err := os.ReadFile("../../addon/Sagalore/SagaloreObjectives.lua")
	if err != nil {
		t.Fatal(err)
	}
	want := "M.CODE_PROTOCOL = " + strconv.Itoa(ProtocolVersion)
	if !strings.Contains(string(raw), want) {
		t.Fatalf("addon schema drifted; want %s", want)
	}
}
