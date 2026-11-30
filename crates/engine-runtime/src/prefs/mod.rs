//! 打字字段用到的偏好类型，以及偏好的读取与补丁。`types` 由 P1C-06 从 client-core 搬入；其余模块由各自的工作包填入。

pub mod edition;
pub mod migrations;
pub mod patch;
pub mod reader;
pub mod types;
pub mod typing;
