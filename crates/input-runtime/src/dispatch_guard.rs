use crate::{InputEngine, Runtime};

/// 派发期间持有运行时，正常返回、报错和 panic 展开都由 Drop 复位查询标记。
pub(crate) struct DispatchGuard<'a, E: InputEngine> {
    pub(crate) runtime: &'a mut Runtime<E>,
}

impl<'a, E: InputEngine> DispatchGuard<'a, E> {
    pub(crate) fn new(runtime: &'a mut Runtime<E>) -> Self {
        runtime.dispatch_live = true;
        Self { runtime }
    }
}

impl<E: InputEngine> Drop for DispatchGuard<'_, E> {
    fn drop(&mut self) {
        self.runtime.dispatch_live = false;
    }
}
