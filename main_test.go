package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseConfigDefaults(t *testing.T) {
	c, err := parseConfig([]byte("mqtt_ip: 192.168.1.2\nmqtt_port: 1883\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !*c.Discovery || c.DiscoveryPrefix != "homeassistant" || c.VolumeInterval != 2 || c.BatteryInterval != 60 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if got := c.brokerURL(); got != "tcp://192.168.1.2:1883" {
		t.Fatalf("brokerURL = %s", got)
	}
}

func TestParseConfigSSLAndOverrides(t *testing.T) {
	c, err := parseConfig([]byte("mqtt_ip: h\nmqtt_port: 8883\nmqtt_ssl: true\ndiscovery: false\nvolume_interval: 5\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.brokerURL() != "ssl://h:8883" || *c.Discovery || c.VolumeInterval != 5 {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestParseConfigRequired(t *testing.T) {
	if _, err := parseConfig([]byte("mqtt_port: 1883\n")); err == nil {
		t.Fatal("expected error without mqtt_ip")
	}
	if _, err := parseConfig([]byte("mqtt_ip: h\n")); err == nil {
		t.Fatal("expected error without mqtt_port")
	}
	// user/password are optional (anonymous brokers)
	if _, err := parseConfig([]byte("mqtt_ip: h\nmqtt_port: 1883\nmqtt_user:\nmqtt_password:\n")); err != nil {
		t.Fatal(err)
	}
}

func TestParseVolume(t *testing.T) {
	if v, err := parseVolume("42"); err != nil || v != 42 {
		t.Fatalf("got %d, %v", v, err)
	}
	for _, bad := range []string{"missing value", "", "abc", "101", "-1"} {
		if _, err := parseVolume(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestParseMute(t *testing.T) {
	if m, err := parseMute("true"); err != nil || !m {
		t.Fatalf("got %v, %v", m, err)
	}
	if _, err := parseMute("missing value"); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseBattery(t *testing.T) {
	out := "Now drawing from 'Battery Power'\n -InternalBattery-0 (id=4653155)\t100%; discharging; 20:00 remaining present: true"
	if got := parseBattery(out); got != "100" {
		t.Fatalf("got %q", got)
	}
	// Mac mini / iMac / Mac Pro: no battery, must not panic
	if got := parseBattery("Now drawing from 'AC Power'"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestSanitizeHostname(t *testing.T) {
	if got := sanitizeHostname("Timothée's MacBook-Pro.local"); got != "TimothesMacBook-Pro" {
		t.Fatalf("got %q", got)
	}
}

func TestDiscoveryEntities(t *testing.T) {
	es := discoveryEntities("mac2mqtt/mbp", "mac2mqtt_mbp", "mbp", "Mac15,3", false)
	seen := map[string]bool{}
	for _, e := range es {
		seen[e.Component+"/"+e.ObjectID] = true
		var p map[string]interface{}
		if err := json.Unmarshal(e.json(), &p); err != nil {
			t.Fatal(err)
		}
		if p["availability_topic"] != "mac2mqtt/mbp/status/alive" {
			t.Fatalf("%s: bad availability", e.ObjectID)
		}
		if !strings.HasPrefix(p["unique_id"].(string), "mac2mqtt_mbp_") {
			t.Fatalf("%s: bad unique_id", e.ObjectID)
		}
		if ct, ok := p["command_topic"]; ok && ct != "mac2mqtt/mbp/command/"+e.ObjectID {
			t.Fatalf("%s: bad command_topic %v", e.ObjectID, ct)
		}
	}
	for _, want := range []string{"number/volume", "switch/mute", "button/sleep", "button/displaysleep", "button/shutdown"} {
		if !seen[want] {
			t.Fatalf("missing %s", want)
		}
	}
	if seen["sensor/battery"] {
		t.Fatal("battery sensor published on a Mac without battery")
	}
	if got := es[0].topic("homeassistant", "mac2mqtt_mbp"); got != "homeassistant/number/mac2mqtt_mbp/volume/config" {
		t.Fatalf("topic = %s", got)
	}
	withBattery := discoveryEntities("mac2mqtt/mbp", "mac2mqtt_mbp", "mbp", "Mac15,3", true)
	if len(withBattery) != len(es)+1 {
		t.Fatal("battery sensor missing on a Mac with battery")
	}
}
