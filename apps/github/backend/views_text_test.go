package main

import "testing"

func TestDrawableTextDropsEmoji(t *testing.T) {
	cases := map[string]string{
		"\u2b50\ufe0f A CLI tool":        "A CLI tool",
		"Rocket \U0001F680 fast":         "Rocket fast",
		"plain · text - kept":            "plain · text - kept",
		"Caf\u00e9 \u00e0 la cr\u00e8me": "Caf\u00e9 \u00e0 la cr\u00e8me",
	}
	for in, want := range cases {
		if got := drawableText(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
