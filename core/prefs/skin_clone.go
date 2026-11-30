package prefs

// Clone 保留全部值，独立复制皮肤中的可选字段，供可复用同步计划交给宿主修改。
func (d TouchKeyboardSkinDesign) Clone() TouchKeyboardSkinDesign {
	d.KeyShape = cloneSkinOption(d.KeyShape)
	d.KeyMaterial = cloneSkinOption(d.KeyMaterial)
	d.KeyOpacity = cloneSkinOption(d.KeyOpacity)
	d.GradientEnd = cloneSkinOption(d.GradientEnd)
	d.GradientHorizontal = cloneSkinOption(d.GradientHorizontal)
	d.PatternOpacity = cloneSkinOption(d.PatternOpacity)
	d.CustomBorderColor = cloneSkinOption(d.CustomBorderColor)
	d.Photo = cloneSkinOption(d.Photo)
	d.PhotoShade = cloneSkinOption(d.PhotoShade)
	d.PhotoPosition = cloneSkinOption(d.PhotoPosition)
	return d
}

func cloneSkinOption[T any](value *T) *T {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
