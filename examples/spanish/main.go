package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os/signal"
	"syscall"

	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

const learnerID = 1

func main() {
	listen := flag.String("listen", "127.0.0.1:7010", "address of the web app")
	db := flag.String("db", "spanish.db", "file that keeps the learner's progress")
	courses := flag.String("courses", "", "folder of course files to import")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx, *listen, *db, *courses)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, listen, db, courses string) error {
	store, err := sqlite.Open(ctx, db)
	if err != nil {
		return fmt.Errorf("open the store: %w", err)
	}
	defer store.Close()

	courseimport.Importer{
		Store: store,
		Rules: spanish.CourseRules,
		Build: func(in course.Import) course.Course { return course.Build(in, nil) },
		Key:   course.WordKey,
	}.AtStartup(ctx, learnerID, courses)

	web, err := webapp.NewServer(listen, webapp.Params{
		AppName:     "Spanish",
		Language:    spanish,
		Scheduler:   practice.NewScheduler(store, drill.CoursePolicy()),
		SessionRepo: store,
		Allowlist:   webapp.NewAllowlist(fmt.Sprint(learnerID)),
		LocalUserID: learnerID,

		Drills:       []study.ItemKind{drill.KindLessonWord, drill.KindSentence},
		ChoiceDrills: []drill.ChoiceDrill{questionWords},

		Courses:            store,
		LearnerPreferences: store,
		Corrections:        store,
		LessonChecks:       store,
		Milestones:         store,
		Mistakes:           store,
	})
	if err != nil {
		return fmt.Errorf("set up the web app: %w", err)
	}

	servers := coordinator.New()
	servers.Register(web)
	return servers.Run(ctx)
}
