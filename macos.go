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

// parseVolume parses "output volume of (get volume settings)".
// Outputs without a software volume (HDMI, some USB/DisplayPort devices)
// return "missing value".
func parseVolume(output string) (int, error) {
	if output == "missing value" {
		return 0, errors.New("current audio output has no adjustable volume")
	}
	i, err := strconv.Atoi(output)
	if err != nil {
		return 0, fmt.Errorf("unexpected volume value %q", output)
	}
	if i < 0 || i > 100 {
		return 0, fmt.Errorf("volume out of range: %d", i)
	}
	return i, nil
}

// parseMute parses "output muted of (get volume settings)".
func parseMute(output string) (bool, error) {
	if output == "missing value" {
		return false, errors.New("current audio output has no mute control")
	}
	b, err := strconv.ParseBool(output)
	if err != nil {
		return false, fmt.Errorf("unexpected mute value %q", output)
	}
	return b, nil
}

func getCurrentVolume() (int, error) {
	out, err := osascript("output volume of (get volume settings)")
	if err != nil {
		return 0, err
	}
	return parseVolume(out)
}

func getMuteStatus() (bool, error) {
	out, err := osascript("output muted of (get volume settings)")
	if err != nil {
		return false, err
	}
	return parseMute(out)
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

var batteryPercent = regexp.MustCompile(`(\d+)%`)

// parseBattery extracts the charge percent from `pmset -g batt`.
// It returns "" on Macs without a battery (Mac mini, iMac, Mac Pro, Studio).
//
//	$ /usr/bin/pmset -g batt
//	Now drawing from 'Battery Power'
//	 -InternalBattery-0 (id=4653155)        100%; discharging; 20:00 remaining present: true
func parseBattery(output string) string {
	res := batteryPercent.FindStringSubmatch(output)
	if len(res) < 2 {
		return ""
	}
	return res[1]
}

func getBatteryChargePercent() (string, error) {
	out, err := runCommand(pmsetPath, "-g", "batt")
	if err != nil {
		return "", err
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
