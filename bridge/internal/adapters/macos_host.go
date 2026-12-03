package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// CommandRunner executes allowlisted local host binaries directly without a shell.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs real OS commands directly via exec.CommandContext.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// LocalHostAdapter controls the real macOS/Linux host running netdeck-bridge:
// CoreAudio volume/mute, Music/MPRIS playback, SPDisplays inspection, DDC/CI external
// monitor control via m1ddc/ddcutil when installed, and Tier-3 display sleep/lock.
type LocalHostAdapter struct {
	runner CommandRunner
}

// NewLocalHostAdapter creates a real local workstation & DDC/CI adapter.
func NewLocalHostAdapter(runner CommandRunner) *LocalHostAdapter {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &LocalHostAdapter{runner: runner}
}

func (a *LocalHostAdapter) Name() string        { return "local_host" }
func (a *LocalHostAdapter) Protocols() []string { return []string{"local_host", "ddc", "display", "media"} }

func (a *LocalHostAdapter) Status() AdapterStatus {
	return AdapterStatus{Name: a.Name(), Configured: true, Connected: true, DeviceCount: 1}
}

// Execute runs real host OS / CoreAudio / DDC/CI operations (zero synthetic state mutation!).
func (a *LocalHostAdapter) Execute(ctx context.Context, _ DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	switch action {
	case "telemetry", "host-telemetry":
		return a.inspectHost(ctx)
	case "display_info", "display-info", "info":
		return a.inspectDisplays(ctx)
	case "ddc_brightness", "ddc-brightness", "dim":
		return a.setDDCBrightness(ctx, params)
	case "media_toggle", "media-toggle", "toggle":
		return a.toggleMedia(ctx)
	case "mute_toggle", "audio-mute", "mute":
		return a.toggleMute(ctx, params)
	case "set_volume":
		return a.setVolume(ctx, params)
	case "lock_screen", "lock-screen":
		return a.lockScreen(ctx)
	default:
		return nil, fmt.Errorf("unsupported local_host action %q", action)
	}
}

func (a *LocalHostAdapter) inspectHost(ctx context.Context) (*ActionResult, error) {
	if runtime.GOOS == "darwin" {
		model, _ := a.runner.Run(ctx, "sysctl", "-n", "hw.model")
		vol, _ := a.runner.Run(ctx, "osascript", "-e", "get volume settings")
		return &ActionResult{
			Output: fmt.Sprintf("Host %s | %s", model, vol),
			State:  map[string]any{"model": model, "audio": vol},
		}, nil
	}
	up, err := a.runner.Run(ctx, "uptime")
	if err != nil {
		return nil, err
	}
	return &ActionResult{Output: up, State: map[string]any{"uptime": up}}, nil
}

func (a *LocalHostAdapter) inspectDisplays(ctx context.Context) (*ActionResult, error) {
	if runtime.GOOS == "darwin" {
		raw, err := a.runner.Run(ctx, "system_profiler", "SPDisplaysDataType", "-json")
		if err != nil {
			return nil, fmt.Errorf("system_profiler failed: %w", err)
		}
		displays := ParseDarwinDisplaysJSON(raw)
		ddcAvail := false
		var ddcLum string
		if _, err := exec.LookPath("m1ddc"); err == nil {
			ddcAvail = true
			ddcLum, _ = a.runner.Run(ctx, "m1ddc", "get", "luminance")
		}
		names := make([]string, 0, len(displays))
		for _, d := range displays {
			names = append(names, fmt.Sprintf("%s (%s)", d.Name, d.Resolution))
		}
		summary := strings.Join(names, ", ")
		if summary == "" {
			summary = "No active display reported"
		}
		return &ActionResult{
			Output: fmt.Sprintf("Displays: %s | m1ddc=%v luminance=%s", summary, ddcAvail, ddcLum),
			State: map[string]any{
				"displays":        displays,
				"m1ddc_installed": ddcAvail,
				"ddc_luminance":   ddcLum,
			},
		}, nil
	}
	out, err := a.runner.Run(ctx, "xrandr", "--current")
	if err != nil {
		return nil, fmt.Errorf("display query failed: %w", err)
	}
	if len(out) > 280 {
		out = out[:280] + "..."
	}
	return &ActionResult{Output: out}, nil
}

func (a *LocalHostAdapter) setDDCBrightness(ctx context.Context, params map[string]any) (*ActionResult, error) {
	level := intParam(params, "brightness", 50)
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("m1ddc"); err != nil {
			return nil, errors.New("DDC/CI control requires m1ddc on Apple Silicon (install via: brew install m1ddc)")
		}
		out, err := a.runner.Run(ctx, "m1ddc", "set", "luminance", strconv.Itoa(level))
		if err != nil {
			return nil, fmt.Errorf("m1ddc set luminance failed: %w", err)
		}
		return &ActionResult{
			Output: fmt.Sprintf("External monitor DDC/CI luminance set to %d%% %s", level, out),
			State:  map[string]any{"ddc_luminance": level},
		}, nil
	}
	if _, err := exec.LookPath("ddcutil"); err != nil {
		return nil, errors.New("DDC/CI control requires ddcutil on Linux")
	}
	out, err := a.runner.Run(ctx, "ddcutil", "setvcp", "10", strconv.Itoa(level))
	if err != nil {
		return nil, fmt.Errorf("ddcutil failed: %w", err)
	}
	return &ActionResult{
		Output: fmt.Sprintf("DDC/CI VCP 0x10 luminance set to %d%% %s", level, out),
		State:  map[string]any{"ddc_luminance": level},
	}, nil
}

func (a *LocalHostAdapter) toggleMedia(ctx context.Context) (*ActionResult, error) {
	if runtime.GOOS == "darwin" {
		script := `
if application "Spotify" is running then
  tell application "Spotify" to playpause
  return "Spotify toggled"
else if application "Music" is running then
  tell application "Music" to playpause
  return "Music toggled"
else
  return "No supported media app (Music/Spotify) running"
end if`
		out, err := a.runner.Run(ctx, "osascript", "-e", script)
		if err != nil {
			return nil, fmt.Errorf("media toggle failed: %w", err)
		}
		return &ActionResult{Output: out}, nil
	}
	out, err := a.runner.Run(ctx, "playerctl", "play-pause")
	if err != nil {
		return nil, fmt.Errorf("playerctl play-pause failed: %w", err)
	}
	if out == "" {
		out = "MPRIS playback toggled"
	}
	return &ActionResult{Output: out}, nil
}

func (a *LocalHostAdapter) toggleMute(ctx context.Context, params map[string]any) (*ActionResult, error) {
	if runtime.GOOS == "darwin" {
		curOut, err := a.runner.Run(ctx, "osascript", "-e", "output muted of (get volume settings)")
		if err != nil {
			return nil, fmt.Errorf("read CoreAudio mute failed: %w", err)
		}
		currentlyMuted := strings.EqualFold(strings.TrimSpace(curOut), "true")
		targetMute := !currentlyMuted
		if v, ok := params["muted"].(bool); ok {
			targetMute = v
		}
		cmdStr := "set volume without output muted"
		if targetMute {
			cmdStr = "set volume with output muted"
		}
		if _, err := a.runner.Run(ctx, "osascript", "-e", cmdStr); err != nil {
			return nil, fmt.Errorf("set CoreAudio mute failed: %w", err)
		}
		return &ActionResult{
			Output: fmt.Sprintf("macOS CoreAudio output muted=%v", targetMute),
			State:  map[string]any{"muted": targetMute},
		}, nil
	}
	if _, err := a.runner.Run(ctx, "pactl", "set-sink-mute", "@DEFAULT_SINK@", "toggle"); err != nil {
		return nil, fmt.Errorf("pactl mute toggle failed: %w", err)
	}
	return &ActionResult{Output: "Audio sink mute toggled"}, nil
}

func (a *LocalHostAdapter) setVolume(ctx context.Context, params map[string]any) (*ActionResult, error) {
	vol := intParam(params, "volume", 50)
	if vol < 0 {
		vol = 0
	}
	if vol > 100 {
		vol = 100
	}
	if runtime.GOOS == "darwin" {
		if _, err := a.runner.Run(ctx, "osascript", "-e", fmt.Sprintf("set volume output volume %d", vol)); err != nil {
			return nil, fmt.Errorf("set CoreAudio volume failed: %w", err)
		}
		return &ActionResult{
			Output: fmt.Sprintf("macOS output volume set to %d%%", vol),
			State:  map[string]any{"volume_percent": vol},
		}, nil
	}
	if _, err := a.runner.Run(ctx, "pactl", "set-sink-volume", "@DEFAULT_SINK@", fmt.Sprintf("%d%%", vol)); err != nil {
		return nil, fmt.Errorf("pactl set-sink-volume failed: %w", err)
	}
	return &ActionResult{Output: fmt.Sprintf("Audio sink volume set to %d%%", vol)}, nil
}

func (a *LocalHostAdapter) lockScreen(ctx context.Context) (*ActionResult, error) {
	if runtime.GOOS == "darwin" {
		if _, err := a.runner.Run(ctx, "pmset", "displaysleepnow"); err != nil {
			return nil, fmt.Errorf("pmset displaysleepnow failed: %w", err)
		}
		return &ActionResult{Output: "macOS display sleep / lock triggered via pmset"}, nil
	}
	if _, err := a.runner.Run(ctx, "loginctl", "lock-session"); err != nil {
		return nil, fmt.Errorf("loginctl lock-session failed: %w", err)
	}
	return &ActionResult{Output: "Linux session locked via loginctl"}, nil
}

// DisplaySummary represents one real attached monitor reported by system_profiler.
type DisplaySummary struct {
	Name       string `json:"name"`
	Resolution string `json:"resolution"`
	Main       bool   `json:"main"`
}

// ParseDarwinDisplaysJSON parses `system_profiler SPDisplaysDataType -json`.
func ParseDarwinDisplaysJSON(raw string) []DisplaySummary {
	var parsed struct {
		GPUs []struct {
			Displays []struct {
				Name       string `json:"_name"`
				Pixels     string `json:"_spdisplays_pixels"`
				Resolution string `json:"spdisplays_resolution"`
				Main       string `json:"spdisplays_main"`
			} `json:"spdisplays_ndrvs"`
		} `json:"SPDisplaysDataType"`
	}
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return nil
	}
	var out []DisplaySummary
	for _, g := range parsed.GPUs {
		for _, d := range g.Displays {
			res := strings.TrimSpace(d.Resolution)
			if res == "" {
				res = strings.TrimSpace(d.Pixels)
			}
			out = append(out, DisplaySummary{
				Name:       strings.TrimSpace(d.Name),
				Resolution: res,
				Main:       d.Main == "spdisplays_yes",
			})
		}
	}
	return out
}
