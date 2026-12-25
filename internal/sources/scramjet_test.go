package sources

import "testing"

func TestScramJetMetaAndConfig(t *testing.T) {
	m := ParseScramJetMeta("mode=user\nkind=build\ncommit=95a6d0d\nabi:qt6-qtbase=6.11.2\n")
	if m["commit"] != "95a6d0d" || m["mode"] != "user" || m["abi:qt6-qtbase"] != "" {
		t.Errorf("meta %v", m)
	}
	c := parseConfig("# config\nBOX_NAME=\"my-distrobox\"\nABI_LEVEL=minor\n  # JOBS=4\n")
	if c["BOX_NAME"] != "my-distrobox" || c["ABI_LEVEL"] != "minor" || c["JOBS"] != "" {
		t.Errorf("config %v", c)
	}
}
