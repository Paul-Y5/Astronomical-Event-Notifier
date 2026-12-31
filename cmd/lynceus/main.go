// Lynceus says whether tonight is worth going out for, and warns before
// something worth seeing happens.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/Paul-Y5/lynceus/internal/artemis"
	"github.com/Paul-Y5/lynceus/internal/neo"
	"github.com/Paul-Y5/lynceus/internal/nightsky"
	"github.com/Paul-Y5/lynceus/internal/notifier"
	"github.com/Paul-Y5/lynceus/internal/platform/bus"
	"github.com/Paul-Y5/lynceus/internal/platform/clock"
	"github.com/Paul-Y5/lynceus/internal/render"
	"github.com/Paul-Y5/lynceus/internal/store/sqlite"
	"github.com/Paul-Y5/lynceus/internal/watch"
)

const usage = `Usage: lynceus <command> [flags]

Commands:
  tonight   is it worth going out tonight, and what will there be to see
  planets   opposition and best night of the year for each planet
  watch     keep running and warn before something worth seeing
  history   alerts already sent

Run "lynceus <command> -h" for its flags.
`

// Exit codes.
const (
	exitOK = iota
	exitFailure
	exitUsage
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	switch name, rest := args[0], args[1:]; name {
	case "tonight":
		return tonight(ctx, rest, stdout, stderr)
	case "planets":
		return planets(ctx, rest, stdout, stderr)
	case "watch":
		return watchSky(ctx, rest, stdout, stderr)
	case "history":
		return history(ctx, rest, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "lynceus: unknown command %q\n\n%s", name, usage)
		return exitUsage
	}
}

func tonight(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags, options := placeFlags("tonight", stderr)
	flags.Func("date", "night starting on `YYYY-MM-DD` (default tonight)", func(value string) error {
		if _, err := time.Parse(time.DateOnly, value); err != nil {
			return errors.New("use YYYY-MM-DD")
		}
		options.Date = value
		return nil
	})
	var bortle int
	flags.Func("bortle", "Bortle `class` of the place, 1 to 9, if you know it", func(value string) error {
		class, err := strconv.Atoi(value)
		if err != nil || class < 1 || class > 9 {
			return errors.New("use a number from 1 to 9")
		}
		bortle = class
		return nil
	})
	if code, ok := parse(flags, options, args); !ok {
		return code
	}
	client, err := nightsky.Find()
	if err != nil {
		return fail(stderr, err)
	}
	report, err := client.Night(ctx, *options)
	if err != nil {
		return fail(stderr, err)
	}

	var near []neo.Asteroid
	var neoErr error
	if !options.Offline && options.Date == "" {
		var all []neo.Asteroid
		now := time.Now()
		all, neoErr = neo.New(os.Getenv("NASA_API_KEY")).Approaches(ctx, now)
		for _, a := range neo.Near(all) {
			if a.At.After(now) {
				near = append(near, a)
			}
		}
	}
	render.Night(stdout, report, near, neoErr, bortle)
	return exitOK
}

func planets(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags, options := placeFlags("planets", stderr)
	year := flags.Int("year", time.Now().Year(), "calendar year")
	if code, ok := parse(flags, options, args); !ok {
		return code
	}
	client, err := nightsky.Find()
	if err != nil {
		return fail(stderr, err)
	}
	report, err := client.Planets(ctx, *options, *year)
	if err != nil {
		return fail(stderr, err)
	}
	render.Planets(stdout, report)
	return exitOK
}

func watchSky(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags, options := placeFlags("watch", stderr)
	withArtemis := flags.Bool("artemis", false, "also remind about the next Artemis mission")
	if code, ok := parse(flags, options, args); !ok {
		return code
	}
	client, err := nightsky.Find()
	if err != nil {
		return fail(stderr, err)
	}
	dir, err := dataDir()
	if err != nil {
		return fail(stderr, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail(stderr, err)
	}
	release, err := watch.Lock(filepath.Join(dir, "lynceus.lock"))
	if err != nil {
		return fail(stderr, err)
	}
	defer release()
	// Without its history, watch would repeat every alert after a restart.
	repo, err := sqlite.Open(filepath.Join(dir, databaseName))
	if err != nil {
		return fail(stderr, err)
	}
	defer repo.Close()

	logger := log.New(stderr, "", log.LstdFlags)
	channels := []notifier.Notifier{notifier.NewConsoleTo(stdout, nil)}
	if desktop, ok := notifier.NewDesktop(); ok {
		channels = append(channels, desktop)
	} else {
		logger.Print("notify-send was not found: alerts will only appear here")
	}

	clk, alerts := clock.New(), bus.New()
	config := watch.Config{Sky: client, Repo: repo, Bus: alerts, Clock: clk, Options: *options, Log: logger}
	if !options.Offline {
		config.Asteroids = neo.New(os.Getenv("NASA_API_KEY"))
	}
	if *withArtemis {
		mission := artemis.CurrentMission()
		config.Artemis = &mission
	}

	dispatcher := watch.NewDispatcher(repo, clk, channels...)
	dispatcher.Log = logger
	queue, unsubscribe := alerts.Subscribe(64)
	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		for alert := range queue {
			// An alert being delivered is still recorded while stopping.
			if err := dispatcher.Handle(context.WithoutCancel(ctx), alert); err != nil {
				logger.Print(err)
			}
		}
	}()

	logger.Print("watching the sky; press Ctrl+C to stop")
	err = watch.New(config).Run(ctx)
	unsubscribe()
	<-delivered
	if err != nil {
		return fail(stderr, err)
	}
	return exitOK
}

func history(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("lynceus history", flag.ContinueOnError)
	flags.SetOutput(stderr)
	limit := flags.Int("limit", 20, "how many alerts to show")
	if code, ok := parse(flags, &nightsky.Options{}, args); !ok {
		return code
	}
	if *limit < 1 {
		fmt.Fprintln(stderr, "lynceus history: --limit must be at least 1")
		return exitUsage
	}
	dir, err := dataDir()
	if err != nil {
		return fail(stderr, err)
	}
	path := filepath.Join(dir, databaseName)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		render.History(stdout, nil)
		return exitOK
	}
	repo, err := sqlite.Open(path)
	if err != nil {
		return fail(stderr, err)
	}
	defer repo.Close()
	events, err := repo.Recent(ctx, *limit)
	if err != nil {
		return fail(stderr, err)
	}
	render.History(stdout, events)
	return exitOK
}

const databaseName = "lynceus.db"

func dataDir() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "lynceus"), nil
}

// placeFlags returns the flags every command shares.
func placeFlags(name string, stderr io.Writer) (*flag.FlagSet, *nightsky.Options) {
	flags := flag.NewFlagSet("lynceus "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	options := &nightsky.Options{}
	degrees := func(target **float64) func(string) error {
		return func(value string) error {
			number, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return errors.New("use decimal degrees, such as 41.15")
			}
			*target = &number
			return nil
		}
	}
	flags.Func("lat", "latitude in `degrees`", degrees(&options.Latitude))
	flags.Func("lon", "longitude in `degrees`", degrees(&options.Longitude))
	flags.StringVar(&options.Timezone, "timezone", "", "time zone, such as Europe/Lisbon")
	flags.BoolVar(&options.Offline, "offline", false, "use no network; needs --lat, --lon and --timezone")
	return flags, options
}

// parse reads args and reports whether the command should go on. When it
// should not, code is the exit code.
func parse(flags *flag.FlagSet, options *nightsky.Options, args []string) (code int, ok bool) {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK, false
		}
		return exitUsage, false
	}
	given := 0
	for _, present := range []bool{options.Latitude != nil, options.Longitude != nil, options.Timezone != ""} {
		if present {
			given++
		}
	}
	var problem string
	switch {
	case flags.NArg() > 0:
		problem = fmt.Sprintf("unexpected argument %q", flags.Arg(0))
	case given != 0 && given != 3:
		problem = "--lat, --lon and --timezone must be given together"
	case given == 0 && options.Offline:
		problem = "--offline needs --lat, --lon and --timezone"
	default:
		return exitOK, true
	}
	fmt.Fprintf(flags.Output(), "%s: %s\n", flags.Name(), problem)
	return exitUsage, false
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "lynceus: %v\n", err)
	return exitFailure
}
