# mac2mqtt

`mac2mqtt` is a program that allows viewing and controlling some aspects of computers running macOS via MQTT.

This fork keeps the original topics and commands, and adds:

 * no crash when the broker is unreachable (boot, wake, away from home): it keeps retrying
 * no crash when a command fails or the audio output has no volume (HDMI…): the error is logged once
 * a 10 second timeout on every system command
 * Home Assistant MQTT discovery (volume slider, mute switch, battery, sleep/display sleep/shutdown buttons)
 * full state re-sent on every reconnect and when Home Assistant restarts
 * optional TLS (`mqtt_ssl`), optional user/password, configurable hostname and intervals
 * no crash on Macs without a battery
 * runs as a per-user LaunchAgent

It publishes to MQTT:

 * current volume
 * volume mute state
 * battery charge percent
 * if macOS is connected to MQTT

You can send commands to MQTT to:

 * change volume
 * mute/unmute
 * put computer to sleep
 * shutdown computer
 * turn off display

## Overview

To control macOS via MQTT using this project you need several elements:

 * File `mac2mqtt` with compiled program (also known as 'binary' or 'executable')
 * File with configuration `mac2mqtt.yaml`. You need to write this file yourself, but you can use file `mac2mqtt.yaml` stored in this repository as a starting point
 * A system that automatically launches mac2mqtt after macOS restarts. You can run `mac2mqtt` manually without such system, but in such case you need to start `mac2mqtt` every time after restarting macOS. Manually running mac2mqtt is a good starting point when setting up the project.
 * MQTT server (it is often called MQTT Broker)
 * Some system what will read data from MQTT and send command to MQTT. Originally this project was created to make it possible to control macOS computer via [Home Assistant](https://www.home-assistant.io/), but any software that work with MQTT can be used with `mac2mqtt`.

It is recommended to put executable file and configuration file in your home directory in the subdirectory `mac2mqtt`:

```
/Users/USERNAME/mac2mqtt/
├── mac2mqtt
└── mac2mqtt.yaml
```

## Installation

There are several ways you can get `mac2mqtt` binary.

### Use pre-compiled binaries

Download the file from GitHub Releases section.

Make sure to download the correct file for your architecture:

 * `mac2mqtt_VERSION_arm64` — use this file for Apple Silicon Macs
 * `mac2mqtt_VERSION_x86_64` — use this file for Intel-based Macs

You need to make downloaded file executable `chmod +x FILE_NAME`.

### Compile the source code yourself

You need golang to be installed on your system — https://go.dev/doc/install

 1. Clone this repo
 2. `cd mac2mqtt/`
 3. `go build .`

This will create file `mac2mqtt` that you can run.

## Running

To run this program you need 2 files in a directory:

```
/Users/USERNAME/mac2mqtt/
├── mac2mqtt
└── mac2mqtt.yaml
```

Take `mac2mqtt.yaml` that is stored in this repository, but edit it, and put your data into it.

Then run `./mac2mqtt` in the terminal. You should see see somthing like this:

    $ ./mac2mqtt
    2021/04/12 10:37:28 Started
    2021/04/12 10:37:29 Connected to MQTT
    2021/04/12 10:37:29 Sending 'true' to topic: mac2mqtt/bessarabov-osx/status/alive

## Running in the background

Run it as a per-user LaunchAgent, so volume and mute act on your login session's audio.

Place `mac2mqtt` and `mac2mqtt.yaml` in `/Users/USERNAME/mac2mqtt/`, copy `com.mac2mqtt.plist`
from this repository to `~/Library/LaunchAgents/com.mac2mqtt.plist`, replace `USERNAME` in it, and run:

    launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.mac2mqtt.plist

To stop it:

    launchctl bootout gui/$(id -u)/com.mac2mqtt

Logs go to `/Users/USERNAME/mac2mqtt/mac2mqtt.log`.

You can also pass another configuration file with `./mac2mqtt -config /path/to/mac2mqtt.yaml`.

## Configuration

Only `mqtt_ip` and `mqtt_port` are required. See `mac2mqtt.yaml` for all options:

| Key | Default | |
|---|---|---|
| `mqtt_user`, `mqtt_password` | empty | Leave empty for anonymous brokers |
| `mqtt_ssl` | `false` | Connect with `ssl://` instead of `tcp://` |
| `mqtt_ssl_insecure` | `false` | Accept a self-signed broker certificate |
| `hostname` | system hostname | Name used in topics `mac2mqtt/HOSTNAME/...` |
| `discovery` | `true` | Publish Home Assistant MQTT discovery configs |
| `discovery_prefix` | `homeassistant` | Home Assistant discovery prefix |
| `volume_interval` | `2` | Seconds between volume/mute reads |
| `battery_interval` | `60` | Seconds between battery reads |

## Home Assistant

With `discovery: true` (the default) the Mac appears automatically as a device in Home Assistant
(Settings → Devices → MQTT) with a volume slider, a mute switch, battery, charging and power adapter sensors (if the Mac has a battery)
and Sleep / Display sleep / Shut down buttons. Entities become unavailable when `mac2mqtt` is disconnected.

The manual configuration below still works if you prefer to turn discovery off.

### Manual Home Assistant config (without discovery)

![](https://user-images.githubusercontent.com/47263/114361105-753c4200-9b7e-11eb-833c-c26a2b7d0e00.png)

`configuration.yaml`:

```yaml
script:
  air2_sleep:
    icon: mdi:laptop
    sequence:
      - service: mqtt.publish
        data:
          topic: "mac2mqtt/bessarabov-osx/command/sleep"
          payload: "sleep"

  air2_shutdown:
    icon: mdi:laptop
    sequence:
      - service: mqtt.publish
        data:
          topic: "mac2mqtt/bessarabov-osx/command/shutdown"
          payload: "shutdown"

  air2_displaysleep:
    icon: mdi:laptop
    sequence:
      - service: mqtt.publish
        data:
          topic: "mac2mqtt/bessarabov-osx/command/displaysleep"
          payload: "displaysleep"

sensor:
  - platform: mqtt
    name: air2_alive
    icon: mdi:laptop
    state_topic: "mac2mqtt/bessarabov-osx/status/alive"

  - platform: mqtt
    name: "air2_battery"
    icon: mdi:battery-high
    unit_of_measurement: "%"
    state_topic: "mac2mqtt/bessarabov-osx/status/battery"

switch:
  - platform: mqtt
    name: air2_mute
    icon: mdi:volume-mute
    state_topic: "mac2mqtt/bessarabov-osx/status/mute"
    command_topic: "mac2mqtt/bessarabov-osx/command/mute"
    payload_on: "true"
    payload_off: "false"

number:
  - platform: mqtt
    name: air2_volume
    icon: mdi:volume-medium
    state_topic: "mac2mqtt/bessarabov-osx/status/volume"
    command_topic: "mac2mqtt/bessarabov-osx/command/volume"
```

`ui-lovelace.yaml`:

```yaml
title: Home
views:
  - path: default_view
    title: Home
    cards:
      - type: entities
        entities:
          - sensor.air2_alive
          - sensor.air2_battery
          - type: 'custom:slider-entity-row'
            entity: number.air2_volume
            min: 0
            max: 100
          - switch.air2_mute
          - type: button
            name: air2
            entity: script.air2_sleep
            action_name: sleep
            tap_action:
              action: call-service
              service: script.air2_sleep
          - type: button
            name: air2
            entity: script.air2_shutdown
            action_name: shutdown
            tap_action:
              action: call-service
              service: script.air2_shutdown
          - type: button
            name: air2
            entity: script.air2_displaysleep
            action_name: displaysleep
            tap_action:
              action: call-service
              service: script.air2_displaysleep

      - type: history-graph
        hours_to_show: 48
        refresh_interval: 0
        entities:
          - sensor.air2_battery
```

## MQTT topics structure

Program is working with several MQTT topics. All topix are prefixed with `mac2mqtt` + `/` + `COMPUTER_NAME`.
For example, topic with current volume on my machine is `mac2mqtt/bessarabov-osx/status/volume`, in this
case the PREFIX if `mac2mqtt/bessarabov-osx`.

`mac2mqtt` send info to the topics `mac2mqtt/COMPUTER_NAME/status/#` and listen for commands in topics
`mac2mqtt/COMPUTER_NAME/command/#`.

### Status MQTT topics

`mac2mqtt` is sending data to those topics.

#### PREFIX + `/status/alive`

There can be `true` of `false` in this topic. If `mac2mqtt` is connected to MQTT server there is `true`.
If `mac2mqtt` is disconnected from MQTT there is `false`. This is the standard MQTT thing called Last Will and Testament.

#### PREFIX + `/status/volume`

The value is the numbers from 0 (inclusive) to 100 (inclusive). The current volume of computer.

The volume is read every 2 seconds (`volume_interval`) and published when it changes, plus on every (re)connect.

#### PREFIX + `/status/mute`

There can be `true` of `false` in this topic. `true` means that the computer volume is muted (no sound),
`false` means that it is not multed.

#### PREFIX + `/status/charging` and PREFIX + `/status/ac_power`

`true` or `false`: whether the battery is charging, and whether a power adapter is connected.
Updated with the battery. Not published on Macs without a battery.

#### PREFIX + `/status/battery`

The value is the nuber up to 100. The charge percent of the battery.

The battery is read every 60 seconds (`battery_interval`) and published when it changes. Not published on Macs without a battery.

### Control MQTT topics

`mac2mqtt` is listening for those topics and executes the actions.

#### PREFIX + `/command/volume`

You can send integer numberf from 0 (inclusive) to 100 (inclusive) to this topic. It will set the volume on the computer.

#### PREFIX + `/command/mute`

You can send `true` of `false` to this topic. When you send `true` the computer is muted. When you send `false` the computer
is unmuted.

#### PREFIX + `/command/sleep`

You can send string `sleep` to this topic. It will put computer to sleep mode. Sending some other value will do nothing.

#### PREFIX + `/command/shutdown`

You can send string `shutdown` to this topic. It will try to shutdown the computer. The way it is done depends on
the user who run the program. If the program is run by `root` the computer will shutdown, but if it is run by ordinary user
the computer will not shut down if there is other user who logged in.

Sending some other value but `shutdown` will do nothing.

#### PREFIX + `/command/displaysleep`

You can send string `displaysleep` to this topic. It will turn off display. Sending some other value will do nothing.
