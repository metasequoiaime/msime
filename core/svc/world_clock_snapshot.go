package svc

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"
	_ "time/tzdata"

	"msime/core/base/sjson"
)

var errWorldClockSnapshotInvalid = errors.New("world_clock_invalid")

type worldClockSnapshotAction struct {
	sjson.DenyUnknownFields
	Operation    string   `json:"operation"`
	Timestamp    int64    `json:"timestamp"`
	SystemZone   string   `json:"system_zone"`
	SystemOffset int      `json:"system_offset"`
	Cities       []string `json:"cities"`
}

type worldClockSnapshotRequest struct {
	sjson.DenyUnknownFields
	Operation    string          `json:"operation"`
	Timestamp    *int64          `json:"timestamp"`
	SystemZone   *string         `json:"system_zone"`
	SystemOffset *int            `json:"system_offset"`
	Cities       json.RawMessage `json:"cities"`
}

func parseWorldClockSnapshot(data []byte) (worldClockSnapshotAction, error) {
	var request worldClockSnapshotRequest
	if err := sjson.Unmarshal(data, &request); err != nil || request.Timestamp == nil || request.SystemZone == nil || request.SystemOffset == nil || len(request.Cities) == 0 || string(request.Cities) == "null" {
		return worldClockSnapshotAction{}, errWorldClockSnapshotInvalid
	}
	var cities []string
	if err := json.Unmarshal(request.Cities, &cities); err != nil {
		return worldClockSnapshotAction{}, errWorldClockSnapshotInvalid
	}
	return worldClockSnapshotAction{
		Operation: request.Operation, Timestamp: *request.Timestamp, SystemZone: *request.SystemZone,
		SystemOffset: *request.SystemOffset, Cities: cities,
	}, nil
}

type worldClockSnapshotCard struct {
	ID             string                     `json:"id"`
	Zone           string                     `json:"zone"`
	Time           string                     `json:"time"`
	Date           string                     `json:"date"`
	Offset         string                     `json:"offset"`
	SolarReference *string                    `json:"solar_reference"`
	Sunrise        *string                    `json:"sunrise"`
	Sunset         *string                    `json:"sunset"`
	Formats        []worldClockSnapshotFormat `json:"formats"`
}

type worldClockSnapshotFormat struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

func worldClockSnapshot(action worldClockSnapshotAction) ([]worldClockSnapshotCard, error) {
	if action.Operation != "snapshot" || len(action.SystemZone) > 128 || action.SystemOffset <= -86400 || action.SystemOffset >= 86400 {
		return nil, errWorldClockSnapshotInvalid
	}
	if len(action.Cities) > worldClockMaxCities {
		return nil, errWorldClockSnapshotInvalid
	}
	seen := make(map[string]struct{}, len(action.Cities))
	for _, id := range action.Cities {
		if _, ok := seen[id]; ok || !worldClockKnownCity(id) {
			return nil, errWorldClockSnapshotInvalid
		}
		seen[id] = struct{}{}
	}
	utc := time.Unix(action.Timestamp, 0).UTC()
	if utc.Year() < 1900 || utc.Year() > 2100 {
		return nil, errWorldClockSnapshotInvalid
	}
	systemOffset := time.FixedZone("system", action.SystemOffset)
	cards := []worldClockSnapshotCard{worldClockSnapshotCardFor("system", action.SystemZone, utc.In(systemOffset), worldClockCityForZone(action.SystemZone))}
	for _, id := range action.Cities {
		city := worldClockCityByID(id)
		if city == nil {
			return nil, errWorldClockSnapshotInvalid
		}
		location, err := time.LoadLocation(city.Zone)
		if err != nil {
			return nil, errWorldClockSnapshotInvalid
		}
		cards = append(cards, worldClockSnapshotCardFor(id, city.Zone, utc.In(location), city))
	}
	return cards, nil
}

func worldClockSnapshotCardFor(id, zone string, date time.Time, reference *worldClockCity) worldClockSnapshotCard {
	weekday := [...]string{"星期一", "星期二", "星期三", "星期四", "星期五", "星期六", "星期日"}[(int(date.Weekday())+6)%7]
	fullDate := date.Format("2006年1月2日") + " " + weekday
	formats := []worldClockSnapshotFormat{
		{Label: "时间", Text: date.Format("15:04")},
		{Label: "时分秒", Text: date.Format("15:04:05")},
		{Label: "日期", Text: date.Format("2006-01-02")},
		{Label: "年日数", Text: date.Format("20060102")},
		{Label: "完整日期", Text: fullDate},
		{Label: "星期", Text: weekday},
		{Label: "日期和时间", Text: date.Format("2006-01-02 15:04:05")},
		{Label: "长时数", Text: date.Format("20060102150405")},
		{Label: "长时符", Text: date.Format("2006-01-02-15:04:05")},
		{Label: "中文日期和时间", Text: fullDate + " " + date.Format("15:04:05")},
		{Label: "12 小时时间", Text: worldClockMeridiem(date.Hour()) + date.Format("03:04:05")},
		{Label: "ISO 8601", Text: date.Format("2006-01-02T15:04:05-07:00")},
		{Label: "Unix 时间", Text: formatInt64(date.Unix())},
	}
	card := worldClockSnapshotCard{
		ID: id, Zone: zone, Time: date.Format("15:04:05"), Date: fullDate,
		Offset: "UTC" + date.Format("-07:00"), Formats: formats,
	}
	if reference != nil {
		card.SolarReference = worldClockStringPtr(reference.ID)
		location := date.Location()
		if referenceLocation, err := time.LoadLocation(reference.Zone); err == nil {
			location = referenceLocation
		}
		if sunrise := worldClockSolarEvent(date, reference, location, true); sunrise != "" {
			card.Sunrise = worldClockStringPtr(sunrise)
		}
		if sunset := worldClockSolarEvent(date, reference, location, false); sunset != "" {
			card.Sunset = worldClockStringPtr(sunset)
		}
	}
	return card
}

func worldClockCityForZone(zone string) *worldClockCity {
	cities := worldClockCatalog()
	for index := range cities {
		if cities[index].Zone == zone {
			return &cities[index]
		}
	}
	return nil
}

func worldClockCityByID(id string) *worldClockCity {
	cities := worldClockCatalog()
	for index := range cities {
		if cities[index].ID == id {
			return &cities[index]
		}
	}
	return nil
}

func worldClockSolarEvent(date time.Time, city *worldClockCity, location *time.Location, morning bool) string {
	year, month, day := date.Date()
	for _, delta := range []int{-1, 0, 1} {
		candidate := time.Date(year, month, day+delta, 12, 0, 0, 0, time.UTC)
		seconds, ok := worldClockSolarEventUnix(candidate, city.Latitude, city.Longitude, morning)
		if !ok {
			continue
		}
		local := time.Unix(seconds, 0).In(location)
		if local.Year() == year && local.Month() == month && local.Day() == day {
			return local.Format("15:04")
		}
	}
	return ""
}

func worldClockSolarEventUnix(date time.Time, latitude, longitude float64, morning bool) (int64, bool) {
	const (
		secondsPerDay = 86400.0
		unixJulian    = 2440587.5
		j2000         = 2451545.0
		pi            = math.Pi
	)
	day := float64(date.Unix())/secondsPerDay + unixJulian - longitude/360
	anomaly := worldClockEuclidean((357.5291+0.98560028*(day-j2000))*pi/180, 2*pi)
	center := (1.9148*math.Sin(anomaly) + 0.02*math.Sin(2*anomaly) + 0.0003*math.Sin(3*anomaly)) * pi / 180
	longitudeEcliptic := worldClockEuclidean(anomaly+center+(102.93005+0.3179526*(day-j2000)/36525)*pi/180+3*pi, 2*pi)
	transit := day + 0.0053*math.Sin(anomaly) - 0.0069*math.Sin(2*longitudeEcliptic)
	declination := math.Asin(math.Sin(longitudeEcliptic) * 0.39779)
	latitudeRad := latitude * pi / 180
	denominator := math.Cos(latitudeRad) * math.Cos(declination)
	numerator := -math.Sin(5*pi/6) - math.Sin(latitudeRad)*math.Sin(declination)
	hourAngle := math.Acos(numerator / denominator)
	if math.IsNaN(hourAngle) {
		return 0, false
	}
	if morning {
		hourAngle = -hourAngle
	}
	return int64((transit + hourAngle/(2*pi) - unixJulian) * secondsPerDay), true
}

func worldClockEuclidean(value, divisor float64) float64 {
	return math.Mod(math.Mod(value, divisor)+divisor, divisor)
}

func worldClockStringPtr(value string) *string { return &value }

func worldClockMeridiem(hour int) string {
	if hour < 12 {
		return "上午"
	}
	return "下午"
}

func formatInt64(value int64) string {
	return strconv.FormatInt(value, 10)
}
