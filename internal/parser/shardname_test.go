package parser

import "testing"

func TestParseShardName(t *testing.T) {
	cases := []struct {
		in, display, version string
	}{
		{"pub_euw1b_10724199_230", "PU EU West 230 (ver. 10724199)", "10724199"},
		{"pub_use1b_sc_alpha_440_10724199_glow_130", "PU US East 440 (ver. 10724199_glow)", "10724199_glow"},
		{"ptu_euw1b_10724199_230", "PTU EU West 230 (ver. 10724199)", "10724199"},
		{"eptu_usw2a_10724199_12", "EPTU US West 12 (ver. 10724199)", "10724199"},
		{"pub_apse2b_10724199_9", "PU AU 9 (ver. 10724199)", "10724199"},
		{"pub_ape1a_10724199_4", "PU AP East 4 (ver. 10724199)", "10724199"},
		{"pub_mars1b_10724199_230", "pub_mars1b_10724199_230", ""},
		{"pub_euw1b_230", "pub_euw1b_230", ""},
		{"not-a-shard", "not-a-shard", ""},
	}
	for _, tc := range cases {
		display, version := ParseShardName(tc.in)
		if display != tc.display || version != tc.version {
			t.Errorf("%s: got %q %q, want %q %q", tc.in, display, version, tc.display, tc.version)
		}
	}
}
