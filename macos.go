package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Paths of the system tools, as variables so tests can substitute fakes
// (go build -ldflags "-X main.osascriptPath=...").
var (
	osascriptPath = "/usr/bin/osascript"
	pmsetPath     = "/usr/bin/pmset"
)

// commandTimeout bounds every external command, so a hung osascript/pmset
// can never block the program.
const commandTimeout = 10 * time.Second

// runCommand runs a command with a timeout and returns its trimmed stdout.
// Errors are returned to the caller instead of terminating the program.
func runCommand(name string, arg ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	stdout, err := exec.CommandContext(ctx, name, arg...).Output()
	out := strings.TrimSpace(string(stdout))

	if ctx.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("%s timed out after %s", name, commandTimeout)
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return out, fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(ee.Stderr)))
		}
		return out, fmt.Errorf("%s: %v", name, err)
	}
	return out, nil
}

func osascript(script string) (string, error) {
	return runCommand(osascriptPath, "-e", script)
}

// parseVolumeSettings parses "get volume settings", which returns both values
// in a single osascript call:
//
//	output volume:50, input volume:75, alert volume:100, output muted:false
//
// Outputs without a software volume (HDMI, some USB/DisplayPort devices)
// report "missing value".
func parseVolumeSettings(output string) (int, bool, error) {
	fields := map[string]string{}
	for _, part := range strings.Split(output, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), ":")
		if ok {
			fields[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	vol, muted := fields["output volume"], fields["output muted"]
	if vol == "missing value" || muted == "missing value" {
		return 0, false, errors.New("current audio output has no adjustable volume")
	}
	i, err := strconv.Atoi(vol)
	if err != nil || i < 0 || i > 100 {
		return 0, false, fmt.Errorf("unexpected volume settings %q", output)
	}
	b, err := strconv.ParseBool(muted)
	if err != nil {
		return 0, false, fmt.Errorf("unexpected volume settings %q", output)
	}
	return i, b, nil
}

func getVolumeSettings() (int, bool, error) {
	out, err := osascript("get volume settings")
	if err != nil {
		return 0, false, err
	}
	return parseVolumeSettings(out)
}

// from 0 to 100
func setVolume(i int) error {
	_, err := osascript("set volume output volume " + strconv.Itoa(i))
	return err
}

// true - turn mute on
// false - turn mute off
func setMute(b bool) error {
	_, err := osascript("set volume output muted " + strconv.FormatBool(b))
	return err
}

var batteryPercent = regexp.MustCompile(`(\d+)%;\s*([^;]+)`)

type battery struct {
	Present  bool
	Percent  int
	Charging bool // the battery is currently charging
	OnAC     bool // a power adapter is connected
}

// parseBattery parses `pmset -g batt`. Present is false on Macs without a
// battery (Mac mini, iMac, Mac Pro, Studio).
//
//	$ /usr/bin/pmset -g batt
//	Now drawing from 'AC Power'
//	 -InternalBattery-0 (id=4653155)	87%; charging; 0:42 remaining present: true
//
// The state is one of: charging, discharging, charged, finishing charge,
// AC attached (plugged in but not charging, e.g. optimized charging).
func parseBattery(output string) battery {
	b := battery{OnAC: strings.Contains(output, "'AC Power'")}
	res := batteryPercent.FindStringSubmatch(output)
	if len(res) < 3 {
		return b
	}
	pct, err := strconv.Atoi(res[1])
	if err != nil {
		return b
	}
	state := strings.TrimSpace(res[2])
	b.Present = true
	b.Percent = pct
	b.Charging = state == "charging" || state == "finishing charge"
	return b
}

func getBattery() (battery, error) {
	out, err := runCommand(pmsetPath, "-g", "batt")
	if err != nil {
		return battery{}, err
	}
	return parseBattery(out), nil
}

func getModel() string {
	out, err := runCommand("/usr/sbin/sysctl", "-n", "hw.model")
	if err != nil || out == "" {
		return "Mac"
	}
	return out
}

func commandSleep() error {
	_, err := runCommand(pmsetPath, "sleepnow")
	return err
}

func commandDisplaySleep() error {
	_, err := runCommand(pmsetPath, "displaysleepnow")
	return err
}

func commandShutdown() error {
	if os.Getuid() == 0 {
		// if the program is run by root user we are doing the most powerfull shutdown - that always shuts down the computer
		_, err := runCommand("/sbin/shutdown", "-h", "now")
		return err
	}
	// if the program is run by ordinary user we are trying to shutdown, but it may fail if the other user is logged in
	_, err := osascript(`tell app "System Events" to shut down`)
	return err
}
