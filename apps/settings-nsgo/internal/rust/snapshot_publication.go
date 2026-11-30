//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"encoding/json"
	"errors"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"msime/core/dictionary/snapshot"
)

type publicationRoot struct {
	Path string `json:"path"`
	FD   *int   `json:"fd"`
}

type publicationRoots struct {
	Resources string            `json:"resources"`
	Roots     []publicationRoot `json:"roots"`
}

var snapshotPublishCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(publishSnapshotCallback)
})

func publishSnapshotCallback(_ purego.CDecl, data *byte, size uintptr) (published int32) {
	defer func() {
		if recover() != nil {
			published = 0
		}
	}()
	if data == nil || size == 0 || size > 1<<20 {
		return 0
	}
	if err := publishSnapshot(unsafe.Slice(data, int(size))); err != nil {
		return 0
	}
	return 1
}

func publishSnapshot(raw []byte) error {
	var request []publicationRoots
	if err := json.Unmarshal(raw, &request); err != nil || len(request) != 2 {
		return errors.New("invalid snapshot publication request")
	}
	active, closeActive, err := request[0].open()
	if err != nil {
		return err
	}
	defer closeActive()
	staged, closeStaged, err := request[1].open()
	if err != nil {
		return err
	}
	defer closeStaged()
	return snapshot.PublishActivation(active, staged)
}

func (r publicationRoots) open() (snapshot.ActivationRoots, func(), error) {
	var roots [3]snapshot.ActivationRoot
	if len(r.Roots) != len(roots) {
		return snapshot.ActivationRoots{}, nil, errors.New("invalid snapshot publication roots")
	}
	closeRoots := func() {
		for _, root := range roots {
			if root.Directory != nil {
				_ = root.Directory.Close()
			}
		}
	}
	for i, root := range r.Roots {
		directory, err := root.openDirectory()
		if err != nil {
			closeRoots()
			return snapshot.ActivationRoots{}, nil, err
		}
		roots[i] = snapshot.ActivationRoot{Path: root.Path, Directory: directory}
	}
	return snapshot.ActivationRoots{UserData: roots[0], Cache: roots[1], Dictionaries: roots[2], Resources: r.Resources}, closeRoots, nil
}
