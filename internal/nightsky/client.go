package nightsky

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const program = "nightsky"

// ErrArguments means that nightsky rejected its arguments, such as an unknown
// time zone. Trying again cannot help.
var ErrArguments = errors.New("nightsky rejected the arguments")

// exitArguments is the exit code of Python's argparse for wrong arguments.
const exitArguments = 2

// Client runs the nightsky program.
type Client struct {
	Path    string
	Timeout time.Duration
}

// Options choose the place and the night. Without coordinates, nightsky
// estimates the location from the IP address.
type Options struct {
	Latitude, Longitude *float64
	Timezone            string
	Date                string // YYYY-MM-DD; empty for tonight
	Offline             bool
}

// Find locates nightsky through LYNCEUS_NIGHTSKY or PATH.
func Find() (*Client, error) {
	name := os.Getenv("LYNCEUS_NIGHTSKY")
	if name == "" {
		name = program
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, fmt.Errorf("nightsky was not found; install it with \"uv tool install ./nightsky\" or set LYNCEUS_NIGHTSKY: %w", err)
	}
	return &Client{Path: path, Timeout: 2 * time.Minute}, nil
}

// Night returns the report for one night.
func (c *Client) Night(ctx context.Context, o Options) (*NightReport, error) {
	report := &NightReport{}
	if err := c.run(ctx, o.arguments(), report); err != nil {
		return nil, err
	}
	return report, nil
}

// Planets returns the report for one calendar year.
func (c *Client) Planets(ctx context.Context, o Options, year int) (*PlanetsReport, error) {
	report := &PlanetsReport{}
	if err := c.run(ctx, append(o.arguments(), "--planets="+strconv.Itoa(year)), report); err != nil {
		return nil, err
	}
	return report, nil
}

// arguments uses the --flag=value form so that negative numbers are never
// mistaken for flags.
func (o Options) arguments() []string {
	args := []string{"--json"}
	if o.Latitude != nil {
		args = append(args, "--lat="+formatDegrees(*o.Latitude))
	}
	if o.Longitude != nil {
		args = append(args, "--lon="+formatDegrees(*o.Longitude))
	}
	if o.Timezone != "" {
		args = append(args, "--timezone="+o.Timezone)
	}
	if o.Date != "" {
		args = append(args, "--date="+o.Date)
	}
	if o.Offline {
		args = append(args, "--offline")
	}
	return args
}

func formatDegrees(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (c *Client) run(ctx context.Context, args []string, report any) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Path, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// More threads use several times the processor time without finishing sooner.
	cmd.Env = append(os.Environ(), "OPENBLAS_NUM_THREADS=1")
	// A grandchild that keeps the pipes open must not block Wait.
	cmd.WaitDelay = time.Second

	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("nightsky took longer than %s", c.Timeout)
		}
		message := strings.TrimSpace(stderr.String())
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == exitArguments {
			// The lines before the last one explain nightsky's own flags.
			last := message[strings.LastIndex(message, "\n")+1:]
			return fmt.Errorf("%w: %s", ErrArguments, strings.TrimPrefix(last, "nightsky: error: "))
		}
		if message != "" {
			return fmt.Errorf("nightsky failed: %s", message)
		}
		return fmt.Errorf("nightsky failed: %w", err)
	}

	var header struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &header); err != nil {
		return fmt.Errorf("the nightsky report could not be read: %w", err)
	}
	if header.SchemaVersion != SchemaVersion {
		return fmt.Errorf("nightsky uses schema version %d, but this program needs %d; install matching versions", header.SchemaVersion, SchemaVersion)
	}
	if err := json.Unmarshal(stdout.Bytes(), report); err != nil {
		return fmt.Errorf("the nightsky report could not be read: %w", err)
	}
	return nil
}
