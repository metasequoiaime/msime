// SPDX-License-Identifier: MPL-2.0

use super::*;

// Android 的具名命令与其余宿主使用同一组编号；直接执行共享解码器，不钉住实现所在文件或 match 排版。
#[test]
fn android_shared_command_numbers_keep_their_actions() {
    let decode = |number| {
        let (action, class) = command(number).expect("known shared command");
        assert!(class.is_none());
        action
    };
    assert!(matches!(decode(8), Action::Command(Command::DeleteForward)));
    assert!(matches!(decode(9), Action::Finish));
    assert!(matches!(
        decode(10),
        Action::Command(Command::CycleKanaVariant)
    ));
    assert!(matches!(decode(16), Action::Command(Command::ConvertHanja)));
    assert!(command(u32::MAX).is_none());
}
