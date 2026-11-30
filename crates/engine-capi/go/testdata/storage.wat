;; SPDX-License-Identifier: MPL-2.0
;; 真实输入钩子在已读合成字节后追加 x，检验 owner 存储回调、失败重试与释放边界。
(module
  (import "msime" "storage_read" (func $read (param i32 i32 i32) (result i32)))
  (import "msime" "storage_write" (func $write (param i32 i32) (result i32)))
  (memory (export "memory") 1 1)
  (func (export "msime_abi") (result i32) i32.const 1)
  (func (export "msime_on_event") (param i32) (result i32) (local $n i32)
    (local.set $n (call $read (i32.const 0) (i32.const 0) (i32.const 256)))
    (i32.store8 (local.get $n) (i32.const 120))
    (drop (call $write (i32.const 0) (i32.add (local.get $n) (i32.const 1))))
    i32.const 0))
