package main

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestFlagsDocumented(t *testing.T) {
	testutil.AssertFlagsDocumented(t, "../../docs/english-prototype.md", flags())
}

func TestEnglishStudyLanguageIsComplete(t *testing.T) {
	if err := englishForMandarin.Validate(); err != nil {
		t.Fatal(err)
	}
	for tag, tutor := range englishForMandarin.Tutor {
		for name, text := range map[string]string{
			"explain": tutor.Explain, "mnemonic": tutor.Mnemonic, "reading tutor": tutor.ReadingTutor,
			"live coach": tutor.LiveCoach, "live review": tutor.LiveReview, "role-play": tutor.RolePlay,
			"live mission": tutor.LiveMission(roleplay.Scenarios()[0]),
		} {
			if strings.Contains(text, "Japanese") || strings.Contains(text, "日文") || strings.Contains(text, "日語") {
				t.Errorf("%s instruction for %s names Japanese: %q", name, tag, text)
			}
		}
	}
}

func TestIrregularPastDrillIsComplete(t *testing.T) {
	if err := irregularPast.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLocalListenFlags(t *testing.T) {
	for _, tt := range []struct{ name, env, flag, want string }{
		{"default", "", "", "127.0.0.1:7004"},
		{"wildcard", ":7004", "", ""},
		{"public flag", "127.0.0.1:7004", "0.0.0.0:7004", ""},
		{"loopback flag", ":7004", "[::1]:7004", "[::1]:7004"},
		{"localhost", "localhost:7004", "", "127.0.0.1:7004"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("UI_LISTEN", tt.env)
			if tt.env == "" {
				if err := os.Unsetenv("UI_LISTEN"); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("LOCAL_USER_ID", "1")
			args := []string{"english-web"}
			if tt.flag != "" {
				args = append(args, "--ui-listen="+tt.flag)
			}
			cmd := &cli.Command{Flags: flags(), Action: func(context.Context, *cli.Command) error {
				got, err := listenAddress(host.UIListen, host.LocalUserID)
				if got != tt.want || (err != nil) != (tt.want == "") {
					t.Fatalf("address=%q, err=%v, want %q", got, err, tt.want)
				}
				return nil
			}}
			if err := cmd.Run(t.Context(), args); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStartupCourseOwner(t *testing.T) {
	for _, tt := range []struct {
		name                              string
		local, dev, admin, explicit, want int64
		mode                              bool
	}{
		{"dev zero", 0, 0, 0, 0, 0, true},
		{"local", 7, 0, 0, 0, 7, false},
		{"local before dev and admin", 7, 9, 5, 0, 7, true},
		{"admin", 0, 0, 5, 0, 5, false},
		{"explicit override", 7, 9, 5, 12, 12, true},
		{"no owner", 0, 0, 0, 0, -1, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store, err := sqlite.Open(t.Context(), ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			host.LocalUserID, devUserID, coursesUserID, devMode, coursesDir = tt.local, tt.dev, tt.explicit, tt.mode, t.TempDir()
			data := strings.Replace(string(workEnglish), "Work English", "Imported course", 1)
			if err := os.WriteFile(filepath.Join(coursesDir, "lesson.json"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := loadCourses(t.Context(), store, &domain.Catalog{}, tt.admin); err != nil {
				t.Fatal(err)
			}
			for _, id := range []int64{0, 5, 7, 9, 12} {
				courses, err := store.Courses(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, course := range courses {
					if course.Title == "Imported course" {
						found = true
					}
				}
				if found != (id == tt.want) {
					t.Fatalf("imported course for %d = %v, want owner %d", id, found, tt.want)
				}
			}
		})
	}
}

func TestAIOpensToTheLocalAccount(t *testing.T) {
	for _, tt := range []struct {
		name       string
		local, dev int64
		mode       bool
		want       string
	}{
		{"no local account", 0, 0, true, ""},
		{"local account", 7, 0, false, "7"},
		{"local and dev accounts", 7, 9, true, "7,9"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			host.LocalUserID, devUserID, devMode = tt.local, tt.dev, tt.mode
			if got := ownAccounts(); got != tt.want {
				t.Errorf("ownAccounts() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnglishAILimits(t *testing.T) {
	dailyExplain, dailyRolePlay, dailyLive, dailyMnemonic = 5, 7, 2, 3
	limits := englishAILimits()
	want := map[ai.Feature]int{
		ai.Explain: 5, ai.RolePlay: 7, ai.Live: 2,
		ai.Reading: 0, ai.Pronounce: 0, ai.Mnemonic: 3,
		ai.Story: 0,
	}
	if !maps.Equal(limits, want) {
		t.Errorf("limits = %v, want %v", limits, want)
	}
}

func TestWorkScenesHaveWordsToPractise(t *testing.T) {
	for _, scene := range workScenes {
		if topic := workTopics[scene.ID]; topic.Words == "" || topic.Pattern == "" {
			t.Errorf("scene %q has topic %+v, want words and a pattern", scene.ID, topic)
		}
	}
	if len(workTopics) != len(workScenes) {
		t.Errorf("%d topics for %d scenes", len(workTopics), len(workScenes))
	}
}
