package runtimeopts

import (
	"context"
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/skin/catalog"
)

// CatalogSource 扫描可写入 Linux 运行时选项的皮肤目录。
type CatalogSource interface {
	SkinCatalog(ctx context.Context, root string) (*catalog.SkinCatalog, error)
}

// ScanCatalog 使用与设置页相同的 Go 皮肤目录。
func ScanCatalog(ctx context.Context, root string) (*catalog.SkinCatalog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !pathtrust.IsAbs(root) {
		return nil, errors.New("skin directory must be absolute")
	}
	skins := catalog.Scan(root)
	return &skins, nil
}
