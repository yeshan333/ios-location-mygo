package locales

import "testing"

func TestLocaleNormalizationAndCatalog(t *testing.T) {
	cases := map[string]string{
		"zh":         "zh-Hans",
		"zh-CN":      "zh-Hans",
		"zh_Hans_CN": "zh-Hans",
		"en":         "en",
		"en-US":      "en",
		"":           "en",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := In("en").StatusCleared(); got != "Real GPS location restored" {
		t.Fatalf("unexpected en StatusCleared: %q", got)
	}
	if got := In("zh-Hans").StatusCleared(); got != "已恢复真实定位" {
		t.Fatalf("unexpected zh-Hans StatusCleared: %q", got)
	}
}
