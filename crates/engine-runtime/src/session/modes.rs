//! 会话的模式切换，由 P1C-25 从 host-api 的 `ffi/input.rs` 和 `ffi/lifecycle.rs` 搬入：宿主经各个 setter 设下的临时覆盖（分页、繁简、标点、专用英文、大写锁定、隐私会话、组码网格、全半角），以及生命周期核心的选择加入和它的几个按键路径调用。都不落盘。
//!
//! 会刷新视图、又可能丢掉组字的 setter 按旁路调用推导生命周期事件，宿主的内置消费者每次调用传入。参数的边界校验（分页的范围）和回复的序列化留在宿主。

use crate::lifecycle::{Call, FeedbackConsumer, SessionLifecycle, COMMIT_OBSERVE_ONLY};
use crate::prefs::types::InputScheme;
use crate::session::options::{
    eighteen_key_shuangpin_grid, engine_chinese_punctuation, fourteen_key_shuangpin_grid,
    host_page_size, nine_key_shuangpin_grid, punctuation_lock_code, scheme_code,
};
use crate::session::state::InputSession;
use crate::{CharacterWidth, KeyGrid};
use serde_json::{json, Value};

impl InputSession {
    /// 宿主的每页候选数覆盖（`size` 已由宿主校验在 1 到 `MAX_CANDIDATE_PAGE_SIZE` 之间）：没有组字时当场换，否则等组字结束后由 `apply_pending` 换。返回 `{"deferred", "view"}`，`deferred` 是这次还没换上。
    pub fn set_candidate_page_size(&mut self, size: u8) -> Result<Value, String> {
        let applied = host_page_size(size);
        if self.runtime.is_idle() {
            self.runtime
                .set_page_size(applied)
                .map_err(|e| e.to_string())?;
        }
        self.page_size_override = Some(size);
        let view = self.runtime.view();
        Ok(json!({"deferred": view.page_size != usize::from(applied), "view": view}))
    }

    /// 即时投影混合候选的中文片段，不改语言集合、组字或磁盘偏好。变体取最新请求的偏好；后续偏好更新可替换本次宿主临时设置。
    pub fn set_multilingual_output(&mut self, traditional: bool) {
        let variant = self
            .requested
            .as_ref()
            .map_or(&self.applied, |snapshot| &snapshot.preferences)
            .traditional_chinese_variant;
        self.runtime.set_multilingual_output(traditional, variant);
    }

    /// 宿主临时切换中英文标点，不写偏好。
    pub fn set_chinese_punctuation(
        &mut self,
        enabled: bool,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<(), String> {
        let lock = self
            .punctuation_lock_override
            .unwrap_or_else(|| punctuation_lock_code(self.applied.punctuation_lock));
        // 没有组字时会刷新视图，暂存着词段时也算：按旁路调用推导。
        let pending = self.lifecycle_begin(Call::SideChannel);
        let switched = self
            .runtime
            .set_chinese_punctuation_enabled(engine_chinese_punctuation(enabled, lock))
            .map_err(|e| e.to_string());
        self.lifecycle_on_error(pending, switched, feedback)?;
        self.punctuation_override = Some(enabled);
        self.lifecycle_settle(pending, feedback);
        Ok(())
    }

    pub fn set_paired_punctuation(&mut self, enabled: bool) -> Result<(), String> {
        self.runtime
            .set_paired_punctuation_enabled(enabled)
            .map_err(|e| e.to_string())?;
        self.paired_punctuation_override = Some(enabled);
        Ok(())
    }

    pub fn set_punctuation_lock(
        &mut self,
        lock: u8,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<(), String> {
        // 同 [`Self::set_chinese_punctuation`]：按旁路调用推导。
        let pending = self.lifecycle_begin(Call::SideChannel);
        let locked = self
            .runtime
            .set_punctuation_lock(lock)
            .map_err(|e| e.to_string());
        self.lifecycle_on_error(pending, locked, feedback)?;
        self.punctuation_lock_override = Some(lock);
        let engine_enabled = self.live_engine_chinese_punctuation();
        let switched = self
            .runtime
            .set_chinese_punctuation_enabled(engine_enabled)
            .map_err(|e| e.to_string());
        self.lifecycle_on_error(pending, switched, feedback)?;
        self.lifecycle_settle(pending, feedback);
        Ok(())
    }

    pub fn set_english_mode(
        &mut self,
        enabled: bool,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<(), String> {
        // 切换专用英文会丢掉正在打的组字（IBus 的 Ctrl+Shift+E 不先上屏就调这里）：按旁路调用推导，组字的 end 和候选的 hidden 才不会丢。
        let pending = self.lifecycle_begin(Call::SideChannel);
        let switched = self
            .runtime
            .set_dedicated_english(enabled)
            .map_err(|e| e.to_string());
        self.lifecycle_on_error(pending, switched, feedback)?;
        self.english_mode = enabled;
        self.lifecycle_settle(pending, feedback);
        Ok(())
    }

    /// 宿主报告大写锁定状态。偏好 `caps_lock_ascii_punctuation` 打开时，大写锁定期间没有组字的标点按英文标点输出（见 [`Self::caps_lock_punctuation`]）。不是持久化的偏好，换会话后由宿主重新报告。
    pub fn set_caps_lock(&mut self, enabled: bool) {
        self.caps_lock = enabled;
    }

    /// 标出隐私会话：隐私模式或不允许学习的输入框。不记打字统计，并立即禁止上屏后联想；学习仍由偏好里的 `learning` 决定。
    pub fn set_private_session(&mut self, enabled: bool) -> Result<(), String> {
        let changed = self.statistics_private != enabled;
        self.statistics_private = enabled;
        if changed {
            self.runtime
                .set_prediction_allowed(!enabled)
                .map_err(|error| error.to_string())?;
        }
        Ok(())
    }

    /// 在组字空闲后开启引擎负责的九键数字处理：全拼九宫格，或注音九键。[`Self::set_key_grid`] 的九键开关，关掉时连 14 键也关掉。
    pub fn set_nine_key_mode(&mut self, enabled: bool) -> Result<(), String> {
        self.runtime
            .set_nine_key_enabled(enabled)
            .map_err(|e| e.to_string())?;
        self.key_grid_override = Some(enabled.then_some(KeyGrid::NineKey));
        Ok(())
    }

    /// 在组字空闲后换引擎的组码网格：0 关，1 九键，2 当前方案的 14 键（全拼或双拼），3 九键双拼，4 全拼 18 键，5 双拼 18 键。双拼表按已应用的偏好取，自定义表不能用时按默认的内置方案；其他取值报错，会话不变。
    pub fn set_key_grid(&mut self, grid: u8) -> Result<(), String> {
        let grid = match grid {
            0 => None,
            1 => Some(KeyGrid::NineKey),
            2 if self.options.scheme == scheme_code(InputScheme::Shuangpin) => {
                Some(fourteen_key_shuangpin_grid(&self.applied))
            }
            2 => Some(KeyGrid::FourteenKey),
            3 => Some(nine_key_shuangpin_grid(&self.applied).0),
            4 => Some(KeyGrid::EighteenKey),
            5 => Some(eighteen_key_shuangpin_grid(&self.applied)),
            _ => return Err("unknown key grid".into()),
        };
        self.runtime.set_key_grid(grid).map_err(|e| e.to_string())?;
        self.key_grid_override = Some(grid);
        Ok(())
    }

    pub fn set_character_width(&mut self, fullwidth: bool) {
        self.runtime.set_character_width(if fullwidth {
            CharacterWidth::Fullwidth
        } else {
            CharacterWidth::Halfwidth
        });
    }

    // ---- 生命周期核心的选择加入（`msime_client_set_lifecycle`、`key`、`set_field_traits`、`set_active`） ----

    /// 让会话选择加入生命周期核心，或给已选择加入的会话换一组位；返回实际启用的位。第一次选择加入时先交 `bind_scripts` 记下脚本插件的位置（授权和包经宿主读，第二个参数是 Engine 的 `user_data`），再把脚本集合挂到 runtime 上，插件指令不等下一次聚焦。最后按 `COMMIT_OBSERVE_ONLY` 停下或恢复候选变换：上屏只能观察时不运行也不重放。
    pub fn set_lifecycle(
        &mut self,
        handle: u64,
        flags: u32,
        feedback: &mut dyn FeedbackConsumer,
        bind_scripts: impl FnOnce(&SessionLifecycle, &str),
    ) -> u32 {
        let accepted = match self.lifecycle.as_deref_mut() {
            Some(state) => state.set_flags(feedback, flags),
            None => {
                let state = SessionLifecycle::new(handle, flags);
                bind_scripts(&state, &self.options.user_data);
                // 脚本插件的候选变换和插件指令的提供者挂在 runtime 上，只在派发类调用里运行；移动端什么都不挂。
                state.attach_scripts(&mut self.runtime);
                let accepted = state.flags();
                self.lifecycle = Some(Box::new(state));
                // 选择加入之前聚焦过的会话，插件指令不等下一次聚焦。
                self.refresh_plugin_commands();
                accepted
            }
        };
        crate::scripts::host::observe_only(&mut self.runtime, accepted & COMMIT_OBSERVE_ONLY != 0);
        accepted
    }

    /// 一次物理按下，见 `SessionLifecycle::key`；没选择加入时返回 0。
    pub fn lifecycle_key(&mut self, feedback: &mut dyn FeedbackConsumer, key: u32) -> u32 {
        self.lifecycle
            .as_deref_mut()
            .map_or(0, |state| state.key(feedback, key))
    }

    /// 报告字段属性，见 `SessionLifecycle::set_traits`；没选择加入时返回 0。
    pub fn lifecycle_set_traits(
        &mut self,
        feedback: &mut dyn FeedbackConsumer,
        traits: u32,
    ) -> u32 {
        self.lifecycle
            .as_deref_mut()
            .map_or(0, |state| state.set_traits(feedback, traits))
    }

    /// 输入法在这个会话里激活或停用；会话已选择加入时返回 true。
    pub fn lifecycle_set_active(
        &mut self,
        feedback: &mut dyn FeedbackConsumer,
        active: bool,
    ) -> bool {
        self.lifecycle.as_deref_mut().is_some_and(|state| {
            state.set_active(feedback, active);
            true
        })
    }
}
