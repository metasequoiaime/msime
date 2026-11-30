package svc

import (
	_ "embed"
	"encoding/json"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/wire"
)

//go:embed data/world_clock_zone.tab
var worldClockZoneTab []byte

const worldClockRequestLimit = 16_384

type worldClockRequest struct {
	sjson.DenyUnknownFields
	Operation string          `json:"operation"`
	Directory string          `json:"directory"`
	Action    json.RawMessage `json:"action"`
}

type worldClockCity struct {
	ID        string  `json:"id"`
	Country   string  `json:"country"`
	Zone      string  `json:"zone"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func init() { addArea("world_clock_catalog", worldClockCatalogRegister) }

func worldClockCatalogRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "world_clock",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, worldClockCall)
}

func worldClockCall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > worldClockRequestLimit {
		return Err("world_clock_invalid", nil)
	}
	var request worldClockRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("world_clock_invalid", nil)
	}
	if request.Operation == "catalog" {
		return OK(worldClockCatalog())
	}
	if len(request.Action) != 0 {
		var action struct {
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil {
			return Err("world_clock_invalid", nil)
		}
		if action.Operation == "snapshot" {
			snapshot, err := parseWorldClockSnapshot(request.Action)
			if err != nil || !pathtrust.IsAbs(request.Directory) {
				return Err("world_clock_invalid", nil)
			}
			cards, err := worldClockSnapshot(snapshot)
			if err != nil {
				return Err(err.Error(), nil)
			}
			return OK(cards)
		}
		if action.Operation == "load" || action.Operation == "add" || action.Operation == "remove" {
			var storedAction struct {
				sjson.DenyUnknownFields
				Operation string `json:"operation"`
				ID        string `json:"id"`
			}
			if err := sjson.Unmarshal(request.Action, &storedAction); err != nil {
				return Err("world_clock_invalid", nil)
			}
			document, err := worldClockStored(request.Directory, storedAction.Operation, storedAction.ID)
			if err == nil {
				return OK(document)
			}
			return Err(err.Error(), nil)
		}
	}
	return Err("world_clock_invalid", nil)
}

func worldClockCatalog() []worldClockCity {
	lines := strings.Split(string(worldClockZoneTab), "\n")
	cities := make([]worldClockCity, 0, len(lines))
	for _, line := range lines {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		coordinates := fields[1]
		split := worldClockCoordinateSplit(coordinates)
		if split < 0 {
			continue
		}
		latitude, okLat := worldClockCoordinate(coordinates[:split], 2)
		longitude, okLon := worldClockCoordinate(coordinates[split:], 3)
		if !okLat || !okLon {
			continue
		}
		cities = append(cities, worldClockCity{ID: fields[2], Country: fields[0], Zone: fields[2], Latitude: latitude, Longitude: longitude})
	}
	cities = append(cities, worldClockCity{ID: "city:beijing", Country: "CN", Zone: "Asia/Shanghai", Latitude: 39.9042, Longitude: 116.4074})
	return cities
}

func worldClockCoordinateSplit(value string) int {
	for index := 1; index < len(value); index++ {
		if value[index] == '+' || value[index] == '-' {
			return index
		}
	}
	return -1
}

func worldClockCoordinate(value string, degrees int) (float64, bool) {
	if len(value) < 1+degrees+2 {
		return 0, false
	}
	sign := 1.0
	if value[0] == '-' {
		sign = -1
	} else if value[0] != '+' {
		return 0, false
	}
	degreeEnd := 1 + degrees
	minuteEnd := degreeEnd + 2
	degree, okDegree := worldClockDigits(value[1:degreeEnd])
	minute, okMinute := worldClockDigits(value[degreeEnd:minuteEnd])
	second := 0
	okSecond := true
	if len(value) > minuteEnd {
		second, okSecond = worldClockDigits(value[minuteEnd:])
	}
	if !okDegree || !okMinute || !okSecond {
		return 0, false
	}
	return sign * (float64(degree) + float64(minute)/60 + float64(second)/3600), true
}

func worldClockDigits(value string) (int, bool) {
	if value == "" {
		return 0, false
	}
	number := 0
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return 0, false
		}
		number = number*10 + int(value[index]-'0')
	}
	return number, true
}
