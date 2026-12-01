package node

import "testing"

func TestGuessCountry(t *testing.T) {
	for name, want := range map[string]string{
		"🇭🇰 香港 01": "HK", "vless-jp-03": "JP", "Los Angeles 2": "US", "台湾HiNet": "TW",
		"伦敦 | 1x": "GB", "Singapore-SG2": "SG", "Direct": "", "Chapter": "",
	} {
		if got := GuessCountry(name); got != want {
			t.Errorf("GuessCountry(%q) = %q, want %q", name, got, want)
		}
	}
	if Flag("jp") != "🇯🇵" || Flag("x") != "" || !HasFlag("🇯🇵 Tokyo") || HasFlag("Tokyo") {
		t.Fatal("flags")
	}
}
