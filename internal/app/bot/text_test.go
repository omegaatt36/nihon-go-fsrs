package telegrambot

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
)

func TestTextFor(t *testing.T) {
	tests := []struct {
		name     string
		tag      string
		fallback string
		want     string
	}{
		{"telegram zh-hant", "zh-hant", "", language.LocaleZhTW},
		{"telegram plain zh", "zh", "", language.LocaleZhTW},
		{"telegram en-US", "en-US", "zh-TW", language.LocaleEN},
		{"unsupported uses fallback", "ja", "zh-TW", language.LocaleZhTW},
		{"unsupported without fallback is English", "ja", "", language.LocaleEN},
		{"stored preference", "zh-TW", "en", language.LocaleZhTW},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := textFor(tt.tag, tt.fallback); got != botTexts[tt.want] {
				t.Errorf("textFor(%q, %q).Welcome = %q, want %q", tt.tag, tt.fallback, got.Welcome, botTexts[tt.want].Welcome)
			}
		})
	}
}

func TestBotTextsAreComplete(t *testing.T) {
	for locale, text := range botTexts {
		fields := map[string]string{
			"OpenButton": text.OpenButton, "Welcome": text.Welcome, "TapButton": text.TapButton,
			"NotAllowed": text.NotAllowed, "OTPCooldown": text.OTPCooldown, "OTPFailed": text.OTPFailed,
			"LoginCode": text.LoginCode, "LoginUsed": text.LoginUsed, "CmdStart": text.CmdStart, "CmdOTP": text.CmdOTP,
		}
		for name, value := range fields {
			if strings.TrimSpace(value) == "" {
				t.Errorf("%s %s is empty", locale, name)
			}
		}
		if strings.Count(text.LoginCode, "%s") != 1 {
			t.Errorf("%s LoginCode must hold one %%s verb: %q", locale, text.LoginCode)
		}
	}
}

func TestCommandSets(t *testing.T) {
	tests := []struct {
		name     string
		withOTP  bool
		wantCmds []string
	}{
		{"with sign-in codes", true, []string{"start", "otp"}},
		{"without sign-in codes", false, []string{"start"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sets := commandSets(tt.withOTP)
			for _, lang := range []string{"", "zh"} {
				commands, ok := sets[lang]
				if !ok {
					t.Fatalf("no command list for language %q", lang)
				}
				var got []string
				for _, c := range commands {
					got = append(got, c.Text)
					if c.Description == "" {
						t.Errorf("language %q command %q has no description", lang, c.Text)
					}
				}
				if strings.Join(got, ",") != strings.Join(tt.wantCmds, ",") {
					t.Errorf("language %q commands = %v, want %v", lang, got, tt.wantCmds)
				}
			}
		})
	}
}
