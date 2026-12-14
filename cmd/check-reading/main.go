package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func main() {
	dataDir := flag.String("data-dir", "", "optional data pack directory (loads reading-sources.json)")
	flag.Parse()

	loaded, err := datapack.Load(*dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load data pack: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r := reading.New(loaded.ReadingSources...)
	failed := false
	for _, source := range r.Sources() {
		feed, err := r.Load(ctx, source.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", source.Name, err)
			failed = true
			continue
		}
		count, ruby := 0, 0
		for _, a := range feed.Articles {
			for _, sentence := range a.Sentences {
				count++
				for _, segment := range sentence {
					if segment.Reading != "" {
						ruby++
					}
				}
			}
		}
		fmt.Printf("%s: %d articles, %d sentences, %d ruby pairs, automatic ruby: %t\n", source.Name, len(feed.Articles), count, ruby, source.AutoRuby)
		if len(feed.Articles) > 0 {
			first := feed.Articles[0]
			fmt.Printf("  First item: %s · %s\n  %s\n", first.Published.Format(time.DateOnly), first.Title, first.URL)
		}
	}
	if failed {
		os.Exit(1)
	}
}
