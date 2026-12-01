//! 只供测试观测：在缓存查询持锁期间记录因单槽被清空或换成其他目录导致的未命中。

use std::cell::Cell;
use std::path::Path;

thread_local! {
    static FOREIGN_MISSES: Cell<usize> = const { Cell::new(0) };
}

pub(crate) fn record_miss(loaded_root: Option<&Path>, requested_root: &Path) {
    if loaded_root != Some(requested_root) {
        FOREIGN_MISSES.with(|misses| misses.set(misses.get() + 1));
    }
}

pub(crate) fn foreign_misses() -> usize {
    FOREIGN_MISSES.with(Cell::get)
}
