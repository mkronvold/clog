package parser

import "testing"

func TestParseShardName(t *testing.T) {
	cases := []struct {
		in, display, build, version string
		ok                          bool
	}{
		{"pub_euw1b_10724199_230", "PU EU West 230", "10724199", "", true},
		{"pub_use1b_sc_alpha_440_10724199_glow_130", "PU US East 130", "10724199_glow", "4.4.0", true},
		{"ptu_euw1b_10724199_230", "PTU EU West 230", "10724199", "", true},
		{"pub_use1b_sc_alpha_4101_10724199_12", "PU US East 12", "10724199", "4101", true},
		{"pub_sae1_10724199_230", "PU South America 230", "10724199", "", true},
		{"pub_aus1_10724199_8", "PU AU 8", "10724199", "", true},
		{"pub_mars1b_10724199_230", "pub_mars1b_10724199_230", "", "", false},
		{"pub_euw1b_230", "pub_euw1b_230", "", "", false},
	}
	for _, tc := range cases {
		got := ParseShardName(tc.in)
		if got.OK != tc.ok || ShardDisplay(tc.in) != tc.display || got.Build != tc.build || got.Version != tc.version {
			t.Errorf("%s: %+v display %q", tc.in, got, ShardDisplay(tc.in))
		}
	}
}

func TestApplyShardLabelsPrefersLog(t *testing.T) {
	sess := Session{
		Build:  "13486822",
		Branch: "sc-alpha-5.0.0",
		Shards: []ShardJoin{{Shard: "pub_use1b_sc_alpha_440_10724199_glow_130"}},
	}
	ApplyShardLabels(&sess)
	sh := sess.Shards[0]
	if sh.ShardDisplay != "PU US East 130" || sh.Build != "13486822" || sh.Version != "5.0.0" {
		t.Fatalf("%+v", sh)
	}
	if sh.BuildFromName != "10724199_glow" {
		t.Fatalf("build from name %q", sh.BuildFromName)
	}
}
