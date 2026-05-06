package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	cds "github.com/skyviewor/go-cds"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "install-skill" {
		runInstallSkill(os.Args[2:])
		return
	}

	runDownload(os.Args[1:])
}

func runDownload(args []string) {
	fs := flag.NewFlagSet("go-cds", flag.ExitOnError)
	var (
		configPath = fs.String("config", "", "Path to a TOML or JSON download config")
		timeout    = fs.Duration("timeout", 0, "Optional overall command timeout, e.g. 30m")
	)
	_ = fs.Parse(args)

	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "missing required -config")
		fs.Usage()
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

func runInstallSkill(args []string) {
	assistant := ""
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		assistant = args[0]
		args = args[1:]
	}

	fs := flag.NewFlagSet("install-skill", flag.ExitOnError)
	mode := fs.String("mode", "local", "Install into the current project (local) or the user's home directory (global)")
	dir := fs.String("dir", ".", "Workspace directory for local installs")
	force := fs.Bool("force", false, "Overwrite files created by a previous skill installation")
	_ = fs.Parse(args)

	if assistant == "" {
		if fs.NArg() < 1 {
			fmt.Fprintln(os.Stderr, "missing assistant target: use codex or claudecode")
			fs.Usage()
			os.Exit(2)
		}
		assistant = fs.Arg(0)
	}

	if assistant == "" {
		fmt.Fprintln(os.Stderr, "missing assistant target: use codex or claudecode")
		fs.Usage()
		os.Exit(2)
	}
	workspace, err := filepath.Abs(*dir)
	if err != nil {
		log.Fatal(err)
	}

	written, err := cds.InstallSkill(workspace, assistant, *mode, *force)
	if err != nil {
		log.Fatal(err)
	}

	targetRoot := workspace
	if *mode == "global" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		targetRoot = home
	}
	fmt.Printf("Installed go-cds %s guidance in %s mode under %s:\n", cds.NormalizeAssistantForDisplay(assistant), *mode, targetRoot)
	for _, path := range written {
		fmt.Printf("- %s\n", path)
	}
}
