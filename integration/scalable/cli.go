package scalable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

func Snapshot(ctx context.Context, portfolio string) ([]byte, error) {
	var feed struct {
		Fetched                  time.Time
		Overview, Cash, Holdings json.RawMessage
	}
	remaining := 8 << 20
	for _, section := range []struct {
		name string
		data *json.RawMessage
	}{
		{"overview", &feed.Overview},
		{"cash-breakdown", &feed.Cash},
		{"holdings", &feed.Holdings},
	} {
		data, err := read(ctx, portfolio, section.name, remaining)
		if err != nil {
			return nil, fmt.Errorf("Scalable %s: %w", section.name, err)
		}
		*section.data = data
		remaining -= len(data)
	}
	feed.Fetched = time.Now().UTC()
	return json.Marshal(feed)
}

func read(ctx context.Context, portfolio, section string, limit int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sc", "broker", section, "--portfolio-id", portfolio, "--json")
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(out, int64(limit)+1))
	if err != nil || len(data) > limit {
		cancel()
	}
	waitErr := cmd.Wait()
	if err != nil || len(data) > limit {
		return nil, errors.New("unreadable or oversized response")
	}
	if waitErr != nil {
		return nil, errors.New("read failed; check portfolio selection, login and service availability")
	}
	if !json.Valid(data) {
		return nil, errors.New("invalid JSON response")
	}
	return data, nil
}
