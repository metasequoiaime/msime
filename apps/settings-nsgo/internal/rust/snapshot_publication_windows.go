package rust

import "msime/core/base/storage"

func (r publicationRoot) openDirectory() (*storage.Directory, error) {
	if err := storage.RejectSymlink(r.Path); err != nil {
		return nil, err
	}
	return storage.OpenPrivateDirectory(r.Path)
}
