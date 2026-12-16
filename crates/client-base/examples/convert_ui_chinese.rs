use msime_client_base::chinese_conversion::{convert_ui_chinese, UiChineseVariant};
use std::io::{self, Write};

fn main() -> Result<(), Box<dyn std::error::Error>> {
    // 一次接收整批原文，所有资源共用同一套锁定词典。
    let source: Vec<String> = serde_json::from_reader(io::stdin().lock())?;
    let converted: Vec<_> = source
        .iter()
        .map(|text| {
            [
                convert_ui_chinese(text, UiChineseVariant::Taiwan),
                convert_ui_chinese(text, UiChineseVariant::HongKong),
            ]
        })
        .collect();
    let mut output = io::stdout().lock();
    serde_json::to_writer(&mut output, &converted)?;
    writeln!(output)?;
    Ok(())
}
