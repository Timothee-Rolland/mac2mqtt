package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v2"
)

type config struct {
	Ip       string `yaml:"mqtt_ip"`
	Port     string `yaml:"mqtt_port"`
	User     string `yaml:"mqtt_user"`
	Password string `yaml:"mqtt_password"`

	// SSL connects with ssl:// instead of tcp://.
	SSL bool `yaml:"mqtt_ssl"`
	// SSLInsecure skips the broker certificate check (self-signed certificates).
	SSLInsecure bool `yaml:"mqtt_ssl_insecure"`

	// Hostname overrides the computer name used in topics (default: system hostname).
	Hostname string `yaml:"hostname"`

	// Discovery publishes Home Assistant MQTT discovery configs (default: true).
	Discovery *bool `yaml:"discovery"`
	// DiscoveryPrefix is the Home Assistant discovery prefix (default: homeassistant).
	DiscoveryPrefix string `yaml:"discovery_prefix"`

	// VolumeInterval is how often volume and mute are read, in seconds (default: 2).
	VolumeInterval int `yaml:"volume_interval"`
	// BatteryInterval is how often the battery is read, in seconds (default: 60).
	BatteryInterval int `yaml:"battery_interval"`
}

const (
	defaultDiscoveryPrefix = "homeassistant"
	defaultVolumeInterval  = 2
	defaultBatteryInterval = 60
)

func loadConfig(path string) (*config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseConfig(content)
}

func parseConfig(content []byte) (*config, error) {
	c := &config{}
	if err := yaml.Unmarshal(content, c); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if c.Ip == "" {
		return nil, errors.New("must specify mqtt_ip in mac2mqtt.yaml")
	}
	if c.Port == "" {
		return nil, errors.New("must specify mqtt_port in mac2mqtt.yaml")
	}
	// mqtt_user / mqtt_password are optional: some brokers allow anonymous clients.
	if c.Discovery == nil {
		t := true
		c.Discovery = &t
	}
	if c.DiscoveryPrefix == "" {
		c.DiscoveryPrefix = defaultDiscoveryPrefix
	}
	if c.VolumeInterval <= 0 {
		c.VolumeInterval = defaultVolumeInterval
	}
	if c.BatteryInterval <= 0 {
		c.BatteryInterval = defaultBatteryInterval
	}
	return c, nil
}

func (c *config) brokerURL() string {
	scheme := "tcp"
	if c.SSL {
		scheme = "ssl"
	}
	return fmt.Sprintf("%s://%s:%s", scheme, c.Ip, c.Port)
}

func (c *config) volumeEvery() time.Duration {
	return time.Duration(c.VolumeInterval) * time.Second
}

func (c *config) batteryEvery() time.Duration {
	return time.Duration(c.BatteryInterval) * time.Second
}

var nonTopicChars = regexp.MustCompile("[^a-zA-Z0-9_-]+")

// sanitizeHostname turns "Name's MacBook.local" into "NamesMacBook".
func sanitizeHostname(h string) string {
	firstPart := strings.Split(h, ".")[0]
	return nonTopicChars.ReplaceAllString(firstPart, "")
}
