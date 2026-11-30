;; 合成授权夹具：声明读取与改写上屏的 import，检查授权不能缺少依赖能力；不执行模块。
(module
  (import "msime" "commit_text" (func (param i32 i32 i32) (result i32)))
  (import "msime" "rewrite_commit" (func (param i32 i32) (result i32)))
  (memory (export "memory") 1)
  (func (export "msime_abi") (result i32) i32.const 1)
  (func (export "msime_on_event") (param i32) (result i32) i32.const 0)
  (func (export "msime_init") (result i32) unreachable))
