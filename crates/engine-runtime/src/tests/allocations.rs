//! 本 crate 单元测试二进制里唯一的计数分配器：运行时的分配测试数当前线程的分配次数和申请字节数（[`count`]、[`count_bytes`]），脚本测试量当前线程净留下的字节数（[`net`]，`scripts/tests.rs` 的 `counting`）。一个测试二进制只能有一个 `#[global_allocator]`，两组测试由 input-runtime 和 script-runtime 并入后共用这一个，各自的读数与并入前相同。

use std::alloc::{GlobalAlloc, Layout, System};
use std::cell::Cell;

thread_local! {
    static COUNT: Cell<usize> = const { Cell::new(0) };
    static BYTES: Cell<usize> = const { Cell::new(0) };
    static NET: Cell<isize> = const { Cell::new(0) };
}

struct Counting;

fn record(size: usize) {
    let _ = COUNT.try_with(|count| count.set(count.get().wrapping_add(1)));
    let _ = BYTES.try_with(|bytes| bytes.set(bytes.get().wrapping_add(size)));
}

fn record_net(delta: isize) {
    let _ = NET.try_with(|net| net.set(net.get() + delta));
}

// 安全：指针和布局原样委托给 System，只在当前线程累计整数。
unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        record(layout.size());
        record_net(layout.size() as isize);
        unsafe { System.alloc(layout) }
    }
    unsafe fn alloc_zeroed(&self, layout: Layout) -> *mut u8 {
        record(layout.size());
        record_net(layout.size() as isize);
        unsafe { System.alloc_zeroed(layout) }
    }
    unsafe fn realloc(&self, pointer: *mut u8, layout: Layout, size: usize) -> *mut u8 {
        record(size);
        record_net(size as isize - layout.size() as isize);
        unsafe { System.realloc(pointer, layout, size) }
    }
    unsafe fn dealloc(&self, pointer: *mut u8, layout: Layout) {
        record_net(-(layout.size() as isize));
        unsafe { System.dealloc(pointer, layout) }
    }
}

#[global_allocator]
static GLOBAL: Counting = Counting;

pub(super) fn count<T>(operation: impl FnOnce() -> T) -> (T, usize) {
    let before = COUNT.with(Cell::get);
    let result = operation();
    (result, COUNT.with(Cell::get).wrapping_sub(before))
}

pub(crate) fn count_bytes<T>(operation: impl FnOnce() -> T) -> (T, usize, usize) {
    let before = BYTES.with(Cell::get);
    let (result, allocations) = count(operation);
    (
        result,
        allocations,
        BYTES.with(Cell::get).wrapping_sub(before),
    )
}

/// 当前线程到目前为止净分配的字节数（分配加、释放减）。
#[cfg_attr(
    not(all(
        feature = "scripts-test-support",
        any(
            target_os = "macos",
            target_os = "windows",
            all(target_os = "linux", not(target_env = "ohos"))
        )
    )),
    allow(dead_code)
)]
pub(crate) fn net() -> isize {
    NET.with(Cell::get)
}
