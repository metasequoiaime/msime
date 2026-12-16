use serde::{Deserialize, Serialize};

/// Android 浮动面板的外观。未选择宽高时沿用原来的自动宽度和当前键盘高度。
#[cfg_attr(feature = "preferences-schema", derive(schemars::JsonSchema))]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct FloatingKeyboardPreferences {
    pub width_dp: Option<u16>,
    pub height_percent: Option<u8>,
    pub transparency_percent: u8,
}

impl FloatingKeyboardPreferences {
    pub const MIN_WIDTH_DP: u16 = 240;
    pub const MAX_WIDTH_DP: u16 = 720;
    pub const MIN_HEIGHT_PERCENT: u8 = 50;
    pub const MAX_HEIGHT_PERCENT: u8 = 170;
    pub const MAX_TRANSPARENCY_PERCENT: u8 = 75;

    pub(super) fn validate(self) -> bool {
        self.width_dp
            .is_none_or(|width| (Self::MIN_WIDTH_DP..=Self::MAX_WIDTH_DP).contains(&width))
            && self.height_percent.is_none_or(|height| {
                (Self::MIN_HEIGHT_PERCENT..=Self::MAX_HEIGHT_PERCENT).contains(&height)
            })
            && self.transparency_percent <= Self::MAX_TRANSPARENCY_PERCENT
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn missing_dimensions_preserve_automatic_sizing_and_full_opacity() {
        let settings: FloatingKeyboardPreferences = serde_json::from_value(json!({})).unwrap();
        assert_eq!(
            settings,
            FloatingKeyboardPreferences {
                width_dp: None,
                height_percent: None,
                transparency_percent: 0,
            }
        );
        assert!(settings.validate());
    }

    #[test]
    fn user_dimensions_and_transparency_must_stay_inside_the_exposed_ranges() {
        let largest = FloatingKeyboardPreferences {
            width_dp: Some(720),
            height_percent: Some(170),
            transparency_percent: 75,
        };
        assert!(largest.validate());
        assert!(!FloatingKeyboardPreferences {
            width_dp: Some(239),
            ..largest
        }
        .validate());
        assert!(!FloatingKeyboardPreferences {
            height_percent: Some(49),
            ..largest
        }
        .validate());
        assert!(!FloatingKeyboardPreferences {
            transparency_percent: 76,
            ..largest
        }
        .validate());
    }
}
