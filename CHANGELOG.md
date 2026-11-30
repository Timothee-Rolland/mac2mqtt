# Changelog for mac2mqtt

```
2.0.0   2026-11-30
        [Major]
        * Never exits on errors: broker unreachable at start, failed or hung commands, audio outputs without volume
        * 10 second timeout on every system command
        * Keeps retrying the MQTT connection (boot, wake, network change)
        * Home Assistant MQTT discovery (volume, mute, battery, sleep, display sleep, shutdown), on by default
        * Re-announces state on reconnect and when Home Assistant restarts
        * Optional TLS (mqtt_ssl, mqtt_ssl_insecure), optional mqtt_user/mqtt_password
        * Configurable hostname, discovery prefix, volume and battery intervals; -config flag
        * Status published on change instead of on every poll
        * No crash on Macs without a battery
        * Battery charging and power adapter state (status/charging, status/ac_power)
        * Volume and mute read with one osascript call; audio calls serialized, slider bursts coalesced
        * Per-user LaunchAgent example (com.mac2mqtt.plist)

1.4.0   2024-03-10
        [Minor]
        * Added go.mod, go.sum and new GitHub Action to create binaries for Apple Silicon Macs & Intel-based Macs

1.3.1   2021-04-24
        [Patch]
        * Sending battery state every 60 seconds instead of 1

1.3.0   2021-04-24
        [Minor]
        * Sending information about battery charge percent to MQTT topic PREFIX + /status/battery

1.2.0   2021-04-13
        [Minor]
        * New command /command/shutdown

1.1.0   2021-04-12
        [Minor]
        * New command /command/displaysleep to turn off mac display

1.0.0   2021-04-12
        [Major]
        * First public release
```
