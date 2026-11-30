package main

import (
	"encoding/json"
)

// discoveryEntity is one Home Assistant MQTT discovery message.
type discoveryEntity struct {
	Component string // number, switch, sensor, button
	ObjectID  string
	Payload   map[string]interface{}
}

func (e discoveryEntity) topic(prefix, nodeID string) string {
	return prefix + "/" + e.Component + "/" + nodeID + "/" + e.ObjectID + "/config"
}

// discoveryEntities returns the Home Assistant discovery configs for this Mac.
// They map onto the original mac2mqtt topics, so manual YAML setups keep working.
func discoveryEntities(topicPrefix, nodeID, hostname, model string, hasBattery bool) []discoveryEntity {
	device := map[string]interface{}{
		"identifiers":  []string{nodeID},
		"name":         hostname,
		"manufacturer": "Apple",
		"model":        model,
		"sw_version":   "mac2mqtt " + version,
	}
	base := func(objectID, name string) map[string]interface{} {
		return map[string]interface{}{
			"name":                  name,
			"unique_id":             nodeID + "_" + objectID,
			"device":                device,
			"availability_topic":    topicPrefix + "/status/alive",
			"payload_available":     "true",
			"payload_not_available": "false",
		}
	}

	volume := base("volume", "Volume")
	volume["state_topic"] = topicPrefix + "/status/volume"
	volume["command_topic"] = topicPrefix + "/command/volume"
	volume["min"] = 0
	volume["max"] = 100
	volume["step"] = 1
	volume["mode"] = "slider"
	volume["unit_of_measurement"] = "%"
	volume["icon"] = "mdi:volume-high"

	mute := base("mute", "Mute")
	mute["state_topic"] = topicPrefix + "/status/mute"
	mute["command_topic"] = topicPrefix + "/command/mute"
	mute["payload_on"] = "true"
	mute["payload_off"] = "false"
	mute["state_on"] = "true"
	mute["state_off"] = "false"
	mute["icon"] = "mdi:volume-off"

	button := func(objectID, name, payload, icon string) discoveryEntity {
		p := base(objectID, name)
		p["command_topic"] = topicPrefix + "/command/" + objectID
		p["payload_press"] = payload
		p["icon"] = icon
		return discoveryEntity{"button", objectID, p}
	}

	entities := []discoveryEntity{
		{"number", "volume", volume},
		{"switch", "mute", mute},
		button("sleep", "Sleep", "sleep", "mdi:sleep"),
		button("displaysleep", "Display sleep", "displaysleep", "mdi:monitor-off"),
		button("shutdown", "Shut down", "shutdown", "mdi:power"),
	}

	if hasBattery {
		battery := base("battery", "Battery")
		battery["state_topic"] = topicPrefix + "/status/battery"
		battery["device_class"] = "battery"
		battery["state_class"] = "measurement"
		battery["unit_of_measurement"] = "%"
		battery["entity_category"] = "diagnostic"
		entities = append(entities, discoveryEntity{"sensor", "battery", battery})

		charging := base("charging", "Charging")
		charging["state_topic"] = topicPrefix + "/status/charging"
		charging["device_class"] = "battery_charging"
		charging["payload_on"] = "true"
		charging["payload_off"] = "false"
		entities = append(entities, discoveryEntity{"binary_sensor", "charging", charging})

		ac := base("ac_power", "Power adapter")
		ac["state_topic"] = topicPrefix + "/status/ac_power"
		ac["device_class"] = "plug"
		ac["payload_on"] = "true"
		ac["payload_off"] = "false"
		entities = append(entities, discoveryEntity{"binary_sensor", "ac_power", ac})
	}

	return entities
}

func (e discoveryEntity) json() []byte {
	b, _ := json.Marshal(e.Payload)
	return b
}
