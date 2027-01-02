package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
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

func TestLocalSignInStaysOnThisComputer(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
		ids  string
	}{
		{"default address", nil, "127.0.0.1:7004", "1"},
		{"open address", []string{"--ui-listen=:7004"}, "", ""},
		{"with a dev account", []string{"--dev-mode", "--dev-user-id=9"}, "127.0.0.1:7004", "1,9"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Cleanup(func() { config, devMode, devUserID = hosting.Config{}, false, 0 })
			cmd := &cli.Command{Flags: flags(), Action: func(context.Context, *cli.Command) error { return keepLocal() }}
			err := cmd.Run(t.Context(), append([]string{"english-web", "--local-user-id=1"}, tt.args...))
			if (err != nil) != (tt.want == "") {
				t.Fatalf("keepLocal() = %v, want an address %q", err, tt.want)
			}
			if err == nil && (config.UIListen != tt.want || config.AllowedUserIDs != tt.ids) {
				t.Errorf("listens on %q for accounts %q, want %q for %q", config.UIListen, config.AllowedUserIDs, tt.want, tt.ids)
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
			config.LocalUserID, devUserID, coursesUserID, devMode, coursesDir = tt.local, tt.dev, tt.explicit, tt.mode, t.TempDir()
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
