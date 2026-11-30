package catalog

import (
	"errors"
	"strings"
)

func scanWindowResources(root, folder string, window map[string]any, summary *SkinSummary) error {
	if err := scanCanvasWindow(root, folder, window, summary); err != nil {
		return err
	}

	if raw, present := window["decoration"]; present {
		table, ok := raw.(map[string]any)
		if !ok {
			return errors.New("invalid decoration")
		}
		if err := scanWindowDecoration(root, folder, table, summary); err != nil {
			return err
		}
	}
	if raw, present := window["background"]; present {
		table, ok := raw.(map[string]any)
		image, hasImage := table["image"].(string)
		if !ok || !hasImage || !containedImage(root, folder, image) {
			return errors.New("invalid background")
		}
		fit, err := tomlOptionalEnum(table, "fit", map[string]bool{"cover": true, "contain": true, "stretch": true})
		if err != nil {
			return errors.New("invalid background")
		}
		opacity, err := tomlOptionalNumber(table, "opacity", 0, 1)
		if err != nil {
			return errors.New("invalid background")
		}
		background := SkinBackground{Image: image, Fit: BackgroundFitCover, Opacity: 1}
		if fit != nil {
			background.Fit = BackgroundFit(*fit)
		}
		if opacity != nil {
			background.Opacity = *opacity
		}
		summary.Background = &background
	}
	return nil
}

func scanWindowDecoration(root, folder string, table map[string]any, summary *SkinSummary) error {
	top, err := tomlNumberDefault(table, "top_inset_dip", 0, 500)
	if err != nil {
		return errors.New("invalid decoration")
	}
	width, err := tomlNumberDefault(table, "width_dip", 0, 1000)
	if err != nil || (top == 0) != (width == 0) {
		return errors.New("invalid decoration")
	}
	summary.DecorationTopDip, summary.DecorationWidthDip = top, width
	image, err := optionalManifestString(table, "image", resourceMaxRelativeBytes)
	if err != nil {
		return err
	}
	if image != nil && (top == 0 || !containedImage(root, folder, *image)) {
		return errors.New("invalid decoration")
	}
	summary.DecorationImage = image
	align, err := optionalManifestString(table, "align", 16)
	if err != nil {
		return err
	}
	if align != nil {
		if err := summary.DecorationAlign.UnmarshalText([]byte(*align)); err != nil {
			return errors.New("invalid decoration")
		}
	}
	if err := scanDecorationMotion(table, summary); err != nil {
		return err
	}
	summary.DecorationCandidate, err = scanDecorationCandidate(table)
	return err
}

func scanDecorationMotion(table map[string]any, summary *SkinSummary) error {
	if !hasTableKey(table, "motion") && !hasTableKey(table, "motion_period_ms") {
		return nil
	}
	if summary.SchemaVersion < 2 {
		return errors.New("decoration motion requires schema_version 2")
	}
	motion, err := tomlOptionalEnum(table, "motion", map[string]bool{"none": true, "float": true, "sway": true, "breathe": true, "bounce": true})
	if err != nil || summary.DecorationTopDip == 0 {
		return errors.New("invalid decoration motion")
	}
	if motion != nil {
		summary.DecorationMotion = DecorationMotion(*motion)
	}
	if raw, present := table["motion_period_ms"]; present {
		period, ok := raw.(int64)
		if !ok || period < 1200 || period > 8000 {
			return errors.New("invalid decoration motion_period_ms")
		}
		summary.DecorationMotionPeriodMs = uint16(period)
	}
	return nil
}

func isImageResource(value string) bool {
	contentType, ok := ResourceContentType(value)
	return ok && strings.HasPrefix(contentType, "image/")
}

func containedImage(root, folder, value string) bool {
	return resourceSafeRelative(value, resourceMaxRelativeBytes) && isImageResource(value) && containedPackageFile(root, folder, value)
}
