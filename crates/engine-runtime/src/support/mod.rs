//! 搬进来的代码共用的底层支撑：诊断日志接收端、有上限的文件读取和 `has_single_link`，由 P1C-07 填入。

pub mod bounded_file;
pub mod diagnostics;
pub mod generation;
pub mod links;
pub mod lock;
pub mod stamp;
