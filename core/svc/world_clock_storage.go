package svc

import (
	"errors"
	"io/fs"
	"strings"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	worldClockMaxCities    = 32
	worldClockFileName     = "WorldClock.json"
	worldClockLockFileName = "WorldClock.json.lock"
	worldClockMaxFileBytes = 8192
)

var (
	errWorldClockCorrupt = errors.New("world_clock_corrupt")
	errWorldClockLimit   = errors.New("world_clock_limit")
	errWorldClockIO      = errors.New("world_clock_io")
)

type worldClockStoredDocument struct {
	sjson.DenyUnknownFields
	Cities []string `json:"cities"`
}

func worldClockStored(root, operation, id string) (worldClockStoredDocument, error) {
	if !pathtrust.IsAbs(root) {
		return worldClockStoredDocument{}, errors.New("world_clock_invalid")
	}
	real, err := storage.CreateDirectoryAndCheck(root)
	if err != nil {
		return worldClockStoredDocument{}, errWorldClockIO
	}
	if !real {
		return worldClockStoredDocument{}, errors.New("world_clock_invalid")
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return worldClockStoredDocument{}, errWorldClockIO
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(worldClockLockFileName)
	if err != nil {
		return worldClockStoredDocument{}, errWorldClockIO
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return worldClockStoredDocument{}, errWorldClockIO
	}
	defer lock.Release()

	document := worldClockStoredDocument{Cities: []string{}}
	file, err := directory.OpenFile(worldClockFileName)
	if errors.Is(err, fs.ErrNotExist) {
		document = worldClockStoredDocument{Cities: []string{}}
	} else if err != nil {
		return worldClockStoredDocument{}, errWorldClockIO
	} else {
		data, readErr := boundedio.ReadBoundedFile(file, worldClockMaxFileBytes, func() error { return errWorldClockCorrupt })
		file.Close()
		if readErr != nil || sjson.Unmarshal(data, &document) != nil || !worldClockStoredValid(document) {
			return worldClockStoredDocument{}, errWorldClockCorrupt
		}
	}

	switch operation {
	case "load":
		return document, nil
	case "add":
		if !worldClockKnownCity(id) {
			return worldClockStoredDocument{}, errors.New("world_clock_invalid")
		}
		for _, existing := range document.Cities {
			if existing == id {
				return document, nil
			}
		}
		if len(document.Cities) >= worldClockMaxCities {
			return worldClockStoredDocument{}, errWorldClockLimit
		}
		document.Cities = append(document.Cities, id)
	case "remove":
		if !worldClockKnownCity(id) {
			return worldClockStoredDocument{}, errors.New("world_clock_invalid")
		}
		filtered := document.Cities[:0]
		for _, existing := range document.Cities {
			if existing != id {
				filtered = append(filtered, existing)
			}
		}
		document.Cities = filtered
	default:
		return worldClockStoredDocument{}, errors.New("world_clock_invalid")
	}
	if !worldClockStoredValid(document) {
		return worldClockStoredDocument{}, errWorldClockCorrupt
	}
	data, err := sjson.Marshal(document)
	if err != nil || len(data) > worldClockMaxFileBytes {
		return worldClockStoredDocument{}, errWorldClockIO
	}
	if err := directory.WriteFile(worldClockFileName, data); err != nil {
		return worldClockStoredDocument{}, errWorldClockIO
	}
	return document, nil
}

func worldClockStoredValid(document worldClockStoredDocument) bool {
	if len(document.Cities) > worldClockMaxCities {
		return false
	}
	seen := make(map[string]struct{}, len(document.Cities))
	for _, id := range document.Cities {
		if !worldClockKnownCity(id) {
			return false
		}
		if _, ok := seen[id]; ok {
			return false
		}
		seen[id] = struct{}{}
	}
	return true
}

func worldClockKnownCity(id string) bool {
	if strings.TrimSpace(id) != id || id == "" {
		return false
	}
	for _, city := range worldClockCatalog() {
		if city.ID == id {
			return true
		}
	}
	return false
}
