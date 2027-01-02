package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func main() {
	var config hosting.Config
	settings := append(config.Settings("127.0.0.1:7010", "spanish.db"), config.AdminSetting(), config.ReminderSetting())
	if err := hosting.AddFlags(flag.CommandLine, settings); err != nil {
		log.Fatal(err)
	}
	courses := flag.String("courses", "", "folder of course files to import")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	var err error
	if flag.Arg(0) == "sign-in-code" {
		err = config.SignInCode(ctx, 0, os.Stdout)
	} else {
		err = run(ctx, config, *courses)
	}
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, config hosting.Config, courses string) error {
	if err := config.KeepLocal(); err != nil {
		return err
	}
	host, err := config.Open(ctx)
	if err != nil {
		return err
	}
	defer host.Close()

	owner := config.LocalUserID
	if owner == 0 {
		owner = host.AdminID
	}
	if owner != 0 {
		courseimport.Importer{
			Store: host.Store,
			Rules: spanish.CourseRules,
			Build: func(in course.Import) course.Course { return course.Build(in, nil) },
			Key:   course.WordKey,
		}.AtStartup(ctx, owner, courses)
	}

	params := host.Params()
	params.AppName = "Spanish"
	params.Language = spanish
	params.Drills = []study.ItemKind{drill.KindLessonWord, drill.KindSentence}
	params.ChoiceDrills = []drill.ChoiceDrill{questionWords}
	params.Mistakes = host.Store
	return host.Run(ctx, params)
}
