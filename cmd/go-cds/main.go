package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	cds "github.com/skyviewor/go-cds"
)

func main() {
	var (
		configPath = flag.String("config", "", "Path to a TOML or JSON download config")
		timeout    = flag.Duration("timeout", 0, "Optional overall command timeout, e.g. 30m")
	)
	flag.Parse()

	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "missing required -config")
		flag.Usage()
		os.Exit(2)
	}

	job, err := cds.LoadJobConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	if *timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *timeout)
		defer cancel()
	}

	result, err := cds.RunJob(ctx, job)
	if err != nil {
		log.Fatal(err)
	}

	reply := result.Reply()
	location := result.Location()
	if reply.RequestID != "" {
		fmt.Printf("request_id=%s\n", reply.RequestID)
	}
	if reply.State != "" {
		fmt.Printf("state=%s\n", reply.State)
	}
	if location != "" {
		fmt.Printf("location=%s\n", location)
	}
	if job.Target != "" {
		fmt.Printf("target=%s\n", job.Target)
	}
	if *timeout > 0 {
		fmt.Printf("timeout=%s\n", (*timeout).Truncate(time.Second))
	}
}
