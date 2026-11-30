//! 设置端使用的双拼方案表与错误投影；设置宿主与引擎 ABI 共用同一份实现。

use serde::Serialize;

use msime_engine::host::{check_shuangpin_custom_profile, shuangpin_builtin_table};
use msime_engine::{
    validate_shuangpin_custom_profile, NineKeyShuangpinError, ShuangpinCustomProfileError,
    ShuangpinCustomTablePart, ShuangpinProfileKind,
};

use crate::prefs::types::{ShuangpinCustomProfile, ShuangpinProfile};
use crate::session::options::{engine_shuangpin_custom_table, profile_code};

/// 偏好里的自定义双拼表能不能用，由 Engine 判定；不能用时是给日志和代理看的英文原因。设置页、MCP 等写偏好的一方保存之前用它校验。
pub fn validate_custom_shuangpin_profile(profile: &ShuangpinCustomProfile) -> Result<(), String> {
    validate_shuangpin_custom_profile(&engine_shuangpin_custom_table(profile))
        .map_err(|error| error.to_string())
}

/// 自定义双拼表为什么不能用，按 Engine 的 `ShuangpinCustomProfileError` 逐项摊开，给设置页按种类写自己的提示、标出出错的那一格。Engine 在第一个错误处就停，所以一次只有一条。
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct ShuangpinCustomProblem {
    pub kind: ShuangpinCustomProblemKind,
    /// 出错的是表的哪一部分：`initials`、`finals` 或 `zero_initials`。编码冲突不属于某一部分，没有这一项；多字母声母占了别的键时是 `initials`。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub part: Option<&'static str>,
    /// 出错的单位，例如 `zh`、`iong`、`er`。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub unit: Option<String>,
    /// 不合法或已被占用的键（已转成小写）。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub key: Option<String>,
    /// 两个音节撞上的那个两键编码，以及这两个音节。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub code: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub first: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub second: Option<String>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum ShuangpinCustomProblemKind {
    UnknownUnit,
    DuplicateUnit,
    MissingUnit,
    InvalidKey,
    InitialKeyTaken,
    AmbiguousCode,
}

impl ShuangpinCustomProblem {
    fn of_kind(kind: ShuangpinCustomProblemKind) -> Self {
        Self {
            kind,
            part: None,
            unit: None,
            key: None,
            code: None,
            first: None,
            second: None,
        }
    }
}

impl From<ShuangpinCustomProfileError> for ShuangpinCustomProblem {
    fn from(error: ShuangpinCustomProfileError) -> Self {
        use ShuangpinCustomProblemKind as Kind;
        match error {
            ShuangpinCustomProfileError::UnknownUnit { part, unit } => Self {
                part: Some(part.name()),
                unit: Some(unit),
                ..Self::of_kind(Kind::UnknownUnit)
            },
            ShuangpinCustomProfileError::DuplicateUnit { part, unit } => Self {
                part: Some(part.name()),
                unit: Some(unit),
                ..Self::of_kind(Kind::DuplicateUnit)
            },
            ShuangpinCustomProfileError::MissingUnit { part, unit } => Self {
                part: Some(part.name()),
                unit: Some(unit.to_owned()),
                ..Self::of_kind(Kind::MissingUnit)
            },
            ShuangpinCustomProfileError::InvalidKey { part, unit, key } => Self {
                part: Some(part.name()),
                unit: Some(unit),
                key: Some(key),
                ..Self::of_kind(Kind::InvalidKey)
            },
            ShuangpinCustomProfileError::InitialKeyTaken { unit, key } => Self {
                part: Some(ShuangpinCustomTablePart::Initials.name()),
                unit: Some(unit.to_owned()),
                key: Some(key),
                ..Self::of_kind(Kind::InitialKeyTaken)
            },
            ShuangpinCustomProfileError::AmbiguousCode {
                code,
                first,
                second,
            } => Self {
                code: Some(code),
                first: Some(first),
                second: Some(second),
                ..Self::of_kind(Kind::AmbiguousCode)
            },
        }
    }
}

/// 编辑中的自定义双拼表有什么问题，能用时是 `None`。结论与 [`validate_custom_shuangpin_profile`] 相同，但用 Engine 不留存的检查：设置页每改一个键就问一次，每张合法的中间表都留下来就是永久泄漏。
pub fn custom_shuangpin_profile_problem(
    profile: &ShuangpinCustomProfile,
) -> Option<ShuangpinCustomProblem> {
    check_shuangpin_custom_profile(&engine_shuangpin_custom_table(profile))
        .err()
        .map(ShuangpinCustomProblem::from)
}

/// 内置双拼方案写成自定义表的样子，作为编辑自定义方案的起点；`Custom` 本身没有内置的表，返回 `None`。
pub fn builtin_shuangpin_custom_profile(
    profile: ShuangpinProfile,
) -> Option<ShuangpinCustomProfile> {
    let table =
        ShuangpinProfileKind::from_u8(profile_code(profile)).and_then(shuangpin_builtin_table)?;
    let map = |pairs: Vec<(String, String)>| pairs.into_iter().collect();
    Some(ShuangpinCustomProfile {
        initials: map(table.initials),
        finals: map(table.finals),
        zero_initials: map(table.zero_initials),
    })
}

impl From<NineKeyShuangpinError> for ShuangpinCustomProblem {
    fn from(error: NineKeyShuangpinError) -> Self {
        use ShuangpinCustomProblemKind as Kind;
        match error {
            NineKeyShuangpinError::UnknownUnit { part, unit } => Self {
                part: Some(part.name()),
                unit: Some(unit),
                ..Self::of_kind(Kind::UnknownUnit)
            },
            NineKeyShuangpinError::DuplicateUnit { part, unit } => Self {
                part: Some(part.name()),
                unit: Some(unit),
                ..Self::of_kind(Kind::DuplicateUnit)
            },
            NineKeyShuangpinError::MissingUnit { part, unit } => Self {
                part: Some(part.name()),
                unit: Some(unit.to_owned()),
                ..Self::of_kind(Kind::MissingUnit)
            },
            NineKeyShuangpinError::InvalidKey { part, unit, key } => Self {
                part: Some(part.name()),
                unit: Some(unit),
                key: Some(key),
                ..Self::of_kind(Kind::InvalidKey)
            },
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn host_support_builtin_tables_keep_the_settings_shape() {
        for profile in [
            ShuangpinProfile::Xiaohe,
            ShuangpinProfile::Ziranma,
            ShuangpinProfile::Shoudao,
            ShuangpinProfile::Microsoft,
            ShuangpinProfile::SmartAbc,
        ] {
            let table = builtin_shuangpin_custom_profile(profile).unwrap();
            assert_eq!(
                (
                    table.initials.len(),
                    table.finals.len(),
                    table.zero_initials.len()
                ),
                (3, 33, 12)
            );
            assert_eq!(custom_shuangpin_profile_problem(&table), None);
            assert_eq!(validate_custom_shuangpin_profile(&table), Ok(()));
        }
        assert_eq!(
            builtin_shuangpin_custom_profile(ShuangpinProfile::Custom),
            None
        );
        assert_eq!(
            builtin_shuangpin_custom_profile(ShuangpinProfile::Microsoft)
                .unwrap()
                .finals["ing"],
            ";"
        );
        assert_eq!(
            builtin_shuangpin_custom_profile(ShuangpinProfile::Xiaohe)
                .unwrap()
                .finals["ing"],
            "k"
        );
    }

    #[test]
    fn host_support_duplicate_unit_keeps_its_error_projection() {
        // 偏好对象的 BTreeMap 不能包含重复单位，直接覆盖引擎原始错误到公共类型的投影。
        let problem = ShuangpinCustomProblem::from(ShuangpinCustomProfileError::DuplicateUnit {
            part: ShuangpinCustomTablePart::Finals,
            unit: "iu".into(),
        });
        assert_eq!(
            serde_json::to_value(problem).unwrap(),
            json!({"kind":"duplicate_unit","part":"finals","unit":"iu"})
        );
        let problem = ShuangpinCustomProblem::from(NineKeyShuangpinError::DuplicateUnit {
            part: ShuangpinCustomTablePart::Initials,
            unit: "zh".into(),
        });
        assert_eq!(
            serde_json::to_value(problem).unwrap(),
            json!({"kind":"duplicate_unit","part":"initials","unit":"zh"})
        );
    }
}
