use super::valid_optional_number;
use serde::{Deserialize, Serialize};

/// iOS 皮肤按点数保存几何覆盖值。未设置的字段交给宿主读取当前设备偏好。
#[cfg_attr(feature = "preferences-schema", derive(schemars::JsonSchema))]
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct TouchKeyboardSkinLayout {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub key_spacing: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub row_spacing: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub horizontal_padding: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub vertical_padding: Option<f64>,
}

impl TouchKeyboardSkinLayout {
    pub(super) fn validate(&self) -> bool {
        valid_optional_number(self.key_spacing, 3.0, 6.0)
            && valid_optional_number(self.row_spacing, 4.0, 10.0)
            && valid_optional_number(self.horizontal_padding, 0.0, 16.0)
            && valid_optional_number(self.vertical_padding, 0.0, 12.0)
    }

    pub(super) fn normalized(self) -> Option<Self> {
        let bounded = |value: Option<f64>, min, max| {
            value
                .filter(|value| value.is_finite())
                .map(|value| value.clamp(min, max))
        };
        let layout = Self {
            key_spacing: bounded(self.key_spacing, 3.0, 6.0),
            row_spacing: bounded(self.row_spacing, 4.0, 10.0),
            horizontal_padding: bounded(self.horizontal_padding, 0.0, 16.0),
            vertical_padding: bounded(self.vertical_padding, 0.0, 12.0),
        };
        (layout != Self::default()).then_some(layout)
    }
}

#[cfg(test)]
mod tests {
    use super::super::TouchKeyboardSkinDesign;
    use super::*;

    #[test]
    fn custom_theme_preserves_ios_layout_overrides_and_omits_absent_values() {
        let mut design = TouchKeyboardSkinDesign::default();
        let legacy = serde_json::to_value(&design).unwrap();
        assert!(legacy.get("iosLayout").is_none());
        assert_eq!(
            serde_json::from_value::<TouchKeyboardSkinDesign>(legacy).unwrap(),
            design
        );

        design.ios_layout = Some(TouchKeyboardSkinLayout {
            key_spacing: Some(4.0),
            horizontal_padding: Some(12.0),
            ..TouchKeyboardSkinLayout::default()
        });
        assert!(design.validate());
        let json = serde_json::to_value(&design).unwrap();
        assert_eq!(
            json["iosLayout"],
            serde_json::json!({"keySpacing": 4.0, "horizontalPadding": 12.0})
        );
        assert_eq!(
            serde_json::from_value::<TouchKeyboardSkinDesign>(json).unwrap(),
            design
        );

        let layout = design.ios_layout.as_mut().unwrap();
        layout.row_spacing = Some(99.0);
        layout.vertical_padding = Some(f64::NAN);
        assert!(!design.validate());
        let normalized = design.normalized();
        assert!(normalized.validate());
        let layout = normalized.ios_layout.unwrap();
        assert_eq!(layout.row_spacing, Some(10.0));
        assert_eq!(layout.vertical_padding, None);
    }
}
