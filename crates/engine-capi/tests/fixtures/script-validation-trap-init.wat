;; 合成模块的源形式；相邻 .wasm 使用同样的类型、函数、内存、导出和代码段，供 Rust 与 Go 对照读取。
;; 初始化一旦执行就陷入；独立校验必须通过，证明它没有实例化或调用 msime_init。
(module
  (memory (export "memory") 1)
  (func (export "msime_abi") (result i32) i32.const 1)
  (func (export "msime_on_event") (param i32) (result i32) i32.const 0)
  (func (export "msime_init") (result i32) unreachable))
