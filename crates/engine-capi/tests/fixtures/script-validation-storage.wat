;; 合成授权夹具：只声明 import，不调用；用于验证能力子集与持久存储撤销，初始化一旦执行就陷入。
(module
  (import "msime" "storage_len" (func (result i32)))
  (import "msime" "commit_text" (func (param i32 i32 i32) (result i32)))
  (memory (export "memory") 1)
  (func (export "msime_abi") (result i32) i32.const 1)
  (func (export "msime_on_event") (param i32) (result i32) i32.const 0)
  (func (export "msime_init") (result i32) unreachable))
