package main

import (
	"crypto/tls"
	"flag"
	"log"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const version = "2.0.0"

type app struct {
	cfg        *config
	hostname   string
	nodeID     string
	model      string
	hasBattery bool
	client     mqtt.Client

	audioMu   sync.Mutex // serializes osascript audio calls
	volumeReq chan int   // latest pending volume command

	mu        sync.Mutex
	published map[string]string // last payload sent per status topic
	lastError map[string]string // last error logged per source, to avoid log spam
}

func (a *app) topicPrefix() string {
	return "mac2mqtt/" + a.hostname
}

// publish sends a payload; unless force is set it is skipped when unchanged.
func (a *app) publish(topic, payload string, retained, force bool) {
	a.mu.Lock()
	if !force && a.published[topic] == payload {
		a.mu.Unlock()
		return
	}
	a.published[topic] = payload
	a.mu.Unlock()

	token := a.client.Publish(topic, 0, retained, payload)
	if !token.WaitTimeout(10 * time.Second) {
		log.Printf("Publish to %s timed out", topic)
		a.forget(topic)
		return
	}
	if err := token.Error(); err != nil {
		log.Printf("Publish to %s failed: %v", topic, err)
		a.forget(topic)
	}
}

func (a *app) forget(topic string) {
	a.mu.Lock()
	delete(a.published, topic)
	a.mu.Unlock()
}

// logError logs an error once until it changes or clears, so a Mac whose
// audio output has no volume doesn't print the same line every 2 seconds.
func (a *app) logError(source string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if a.lastError[source] == msg {
		return
	}
	a.lastError[source] = msg
	if err != nil {
		log.Printf("%s: %v", source, err)
	} else {
		log.Printf("%s: OK again", source)
	}
}

// updateAudio reads volume and mute with a single osascript call and
// publishes them. Audio access is serialized by audioMu: concurrent osascript
// calls (poll + slider commands) pile up and time out.
func (a *app) updateAudio(force bool) {
	a.audioMu.Lock()
	defer a.audioMu.Unlock()
	a.updateAudioLocked(force)
}

func (a *app) updateAudioLocked(force bool) {
	v, m, err := getVolumeSettings()
	a.logError("volume", err)
	if err == nil {
		a.publish(a.topicPrefix()+"/status/volume", strconv.Itoa(v), false, force)
		a.publish(a.topicPrefix()+"/status/mute", strconv.FormatBool(m), false, force)
	}
}

// pollAudio skips the periodic read while a command is being applied.
func (a *app) pollAudio() {
	if !a.audioMu.TryLock() {
		return
	}
	defer a.audioMu.Unlock()
	a.updateAudioLocked(false)
}

// volumeWorker applies volume commands one at a time. Only the latest
// requested value is kept, so dragging a slider doesn't queue dozens of
// osascript calls.
func (a *app) volumeWorker() {
	for v := range a.volumeReq {
		a.audioMu.Lock()
		if err := setVolume(v); err != nil {
			log.Printf("Set volume failed: %v", err)
		}
		a.updateAudioLocked(true)
		a.audioMu.Unlock()
	}
}

func (a *app) requestVolume(v int) {
	select {
	case <-a.volumeReq: // drop a pending, not yet applied value
	default:
	}
	a.volumeReq <- v
}

func (a *app) updateBattery(force bool) {
	if !a.hasBattery {
		return
	}
	b, err := getBattery()
	a.logError("battery", err)
	if err != nil || !b.Present {
		return
	}
	a.publish(a.topicPrefix()+"/status/battery", strconv.Itoa(b.Percent), false, force)
	a.publish(a.topicPrefix()+"/status/charging", strconv.FormatBool(b.Charging), false, force)
	a.publish(a.topicPrefix()+"/status/ac_power", strconv.FormatBool(b.OnAC), false, force)
}

// announce marks the Mac online, (re)sends discovery configs and the full
// current state. Called on every (re)connect and when Home Assistant restarts.
func (a *app) announce() {
	a.publish(a.topicPrefix()+"/status/alive", "true", true, true)
	log.Println("Sending 'true' to topic: " + a.topicPrefix() + "/status/alive")

	if *a.cfg.Discovery {
		for _, e := range discoveryEntities(a.topicPrefix(), a.nodeID, a.hostname, a.model, a.hasBattery) {
			a.publish(e.topic(a.cfg.DiscoveryPrefix, a.nodeID), string(e.json()), true, true)
		}
	}

	a.updateAudio(true)
	a.updateBattery(true)
}

func (a *app) subscribe(topic string, handler mqtt.MessageHandler) {
	token := a.client.Subscribe(topic, 0, handler)
	if !token.WaitTimeout(10 * time.Second) {
		log.Printf("Subscribe to %s timed out", topic)
		return
	}
	if err := token.Error(); err != nil {
		log.Printf("Subscribe to %s failed: %v", topic, err)
		return
	}
	log.Printf("Subscribed to topic: %s", topic)
}

func (a *app) onConnect(_ mqtt.Client) {
	log.Println("Connected to MQTT")
	// Run outside the paho callback: announce publishes and waits on tokens.
	go func() {
		a.subscribe(a.topicPrefix()+"/command/#", a.onCommand)
		if *a.cfg.Discovery {
			a.subscribe(a.cfg.DiscoveryPrefix+"/status", a.onHAStatus)
		}
		a.announce()
	}()
}

// onHAStatus re-announces when Home Assistant (re)starts and sends its
// birth message, so entities don't stay unavailable or stale.
func (a *app) onHAStatus(_ mqtt.Client, msg mqtt.Message) {
	if string(msg.Payload()) == "online" {
		log.Println("Home Assistant came online, re-announcing")
		go a.announce()
	}
}

func (a *app) onCommand(_ mqtt.Client, msg mqtt.Message) {
	payload := string(msg.Payload())
	prefix := a.topicPrefix() + "/command/"

	switch msg.Topic() {

	case prefix + "volume":
		i, err := strconv.Atoi(payload)
		if err != nil || i < 0 || i > 100 {
			log.Printf("Incorrect volume value: %q", payload)
			return
		}
		a.requestVolume(i)

	case prefix + "mute":
		b, err := strconv.ParseBool(payload)
		if err != nil {
			log.Printf("Incorrect mute value: %q", payload)
			return
		}
		a.audioMu.Lock()
		if err := setMute(b); err != nil {
			log.Printf("Set mute failed: %v", err)
		}
		a.updateAudioLocked(true)
		a.audioMu.Unlock()

	case prefix + "sleep":
		if payload == "sleep" {
			logIfError("Sleep", commandSleep())
		}

	case prefix + "displaysleep":
		if payload == "displaysleep" {
			logIfError("Display sleep", commandDisplaySleep())
		}

	case prefix + "shutdown":
		if payload == "shutdown" {
			logIfError("Shutdown", commandShutdown())
		}
	}
}

func logIfError(what string, err error) {
	if err != nil {
		log.Printf("%s failed: %v", what, err)
	}
}

func (a *app) newClient() mqtt.Client {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(a.cfg.brokerURL())
	opts.SetClientID("mac2mqtt-" + a.hostname)
	if a.cfg.User != "" {
		opts.SetUsername(a.cfg.User)
	}
	if a.cfg.Password != "" {
		opts.SetPassword(a.cfg.Password)
	}
	if a.cfg.SSL {
		opts.SetTLSConfig(&tls.Config{InsecureSkipVerify: a.cfg.SSLInsecure}) //nolint:gosec // opt-in for self-signed brokers
	}
	opts.SetKeepAlive(30 * time.Second)
	opts.SetConnectTimeout(10 * time.Second)
	// Keep trying instead of exiting when the broker isn't reachable yet
	// (boot, wake from sleep, network change, away from home).
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(10 * time.Second)
	opts.SetAutoReconnect(true)
	opts.SetMaxReconnectInterval(time.Minute)
	// Handle each message in its own goroutine so a slow command can't block the client.
	opts.SetOrderMatters(false)
	opts.OnConnect = a.onConnect
	opts.OnConnectionLost = func(_ mqtt.Client, err error) {
		log.Printf("Disconnected from MQTT: %v (reconnecting)", err)
	}
	opts.SetWill(a.topicPrefix()+"/status/alive", "false", 0, true)
	return mqtt.NewClient(opts)
}

func main() {
	configPath := flag.String("config", "mac2mqtt.yaml", "path to the configuration file")
	flag.Parse()

	log.Printf("Started mac2mqtt %s", version)

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	hostname := cfg.Hostname
	if hostname == "" {
		h, err := os.Hostname()
		if err != nil {
			log.Fatal(err)
		}
		hostname = h
	}
	hostname = sanitizeHostname(hostname)
	if hostname == "" {
		log.Fatal("could not determine a hostname, set `hostname` in mac2mqtt.yaml")
	}

	bat, batteryErr := getBattery()

	a := &app{
		cfg:        cfg,
		hostname:   hostname,
		nodeID:     "mac2mqtt_" + hostname,
		model:      getModel(),
		hasBattery: batteryErr == nil && bat.Present,
		volumeReq:  make(chan int, 1),
		published:  map[string]string{},
		lastError:  map[string]string{},
	}
	go a.volumeWorker()
	a.client = a.newClient()
	// With ConnectRetry the token only completes once connected: don't block on it.
	a.client.Connect()

	go func() {
		volumeTicker := time.NewTicker(cfg.volumeEvery())
		batteryTicker := time.NewTicker(cfg.batteryEvery())
		defer volumeTicker.Stop()
		defer batteryTicker.Stop()
		for {
			select {
			case <-volumeTicker.C:
				if a.client.IsConnectionOpen() {
					a.pollAudio()
				}
			case <-batteryTicker.C:
				if a.client.IsConnectionOpen() {
					a.updateBattery(false)
				}
			}
		}
	}()

	// On launchctl stop/unload: mark offline right away instead of waiting for the will.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	<-sigs
	log.Println("Stopping")
	if a.client.IsConnectionOpen() {
		a.client.Publish(a.topicPrefix()+"/status/alive", 0, true, "false").WaitTimeout(2 * time.Second)
	}
	a.client.Disconnect(500)
}
