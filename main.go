package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

type Platform struct {
	GOOS   string
	GOARCH string
}

func main() {
	var namePrefix string
	var parallel int
	flag.StringVar(&namePrefix, "n", "", "Prefix of file")
	flag.IntVar(&parallel, "p", 0, "Number of parallel tasks (default: CPU count)")
	flag.Parse()

	if namePrefix == "" {
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("Please input prefix of file: ")
		input, _ := reader.ReadString('\n')
		namePrefix = strings.TrimSpace(input)
		if namePrefix == "" {
			namePrefix = "go"
		}
	}

	if parallel <= 0 {
		reader := bufio.NewReader(os.Stdin)
		fmt.Printf("Please input number of parallel tasks (default: %d): ", runtime.NumCPU())
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)

		if input != "" {
			if p, err := strconv.Atoi(input); err == nil && p > 0 {
				parallel = p
			} else {
				fmt.Printf("⚠️  Invalid input, using default: %d\n", runtime.NumCPU())
				parallel = runtime.NumCPU()
			}
		} else {
			parallel = runtime.NumCPU()
		}
	}

	maxParallel := runtime.NumCPU() * 4
	if parallel > maxParallel {
		fmt.Printf("⚠️  Parallel tasks (%d) exceeds recommended maximum (%d), limiting to %d\n",
			parallel, maxParallel, maxParallel)
		parallel = maxParallel
	}

	err := os.MkdirAll("dists", 0755)
	if err != nil {
		fmt.Printf("❌ Failed to create dists: %v\n", err)
		return
	}

	os.Setenv("CGO_ENABLED", "0")

	platforms, err := getPlatforms()
	if err != nil {
		fmt.Printf("❌ Get support platforms: %v\n", err)
		return
	}

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, parallel)

	fmt.Printf("🚀 Start compile with prefix: %s\n", namePrefix)
	fmt.Printf("📦 Dest platforms: %d\n", len(platforms))
	fmt.Printf("⚡ Parallel tasks: %d\n", parallel)

	for _, platform := range platforms {
		wg.Add(1)
		semaphore <- struct{}{}

		go func(p Platform) {
			defer wg.Done()
			defer func() { <-semaphore }()

			compilePlatform(p, namePrefix)
		}(platform)
	}

	wg.Wait()
	fmt.Printf("\n🎉 All compile tasks done! Output file under dists.\n")
}

func getPlatforms() ([]Platform, error) {
	cmd := exec.Command("go", "tool", "dist", "list")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var platforms []Platform
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")

	for _, line := range lines {
		parts := strings.Split(line, "/")
		if len(parts) != 2 {
			continue
		}

		goos, goarch := parts[0], parts[1]

		if goos == "ios" || goos == "android" || goos == "js" || goos == "wasip1" {
			continue
		}

		platforms = append(platforms, Platform{GOOS: goos, GOARCH: goarch})
	}

	return platforms, nil
}

func compilePlatform(platform Platform, namePrefix string) {
	suffix := ""
	if platform.GOOS == "windows" {
		suffix = ".exe"
	}

	outputFile := fmt.Sprintf("dists/%s-%s-%s%s", namePrefix, platform.GOOS, platform.GOARCH, suffix)

	fmt.Printf("🛠  Compiling: %s/%s\n", platform.GOOS, platform.GOARCH)

	cmd := exec.Command("go", "build",
		"-ldflags=-s -w",
		"-trimpath",
		"-o", outputFile,
		".")

	cmd.Env = append(os.Environ(),
		fmt.Sprintf("GOOS=%s", platform.GOOS),
		fmt.Sprintf("GOARCH=%s", platform.GOARCH),
		"CGO_ENABLED=0",
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Printf("❌ Failed: %s/%s - %v\n%s", platform.GOOS, platform.GOARCH, err, string(output))
	} else {
		fmt.Printf("✅ Done: %s/%s → %s\n", platform.GOOS, platform.GOARCH, outputFile)
	}
}
