//! 从 Core Text 返回的 OpenType name 表选中文族名，不受系统首选语言影响。

fn word(data: &[u8], offset: usize) -> Option<usize> {
    Some(u16::from_be_bytes(data.get(offset..offset + 2)?.try_into().ok()?) as usize)
}

pub(super) fn family(data: &[u8]) -> Option<String> {
    let count = word(data, 2)?;
    let start = word(data, 4)?;
    let records = data.get(6..6 + count * 12)?;
    if start < 6 + records.len() {
        return None;
    }
    let strings = data.get(start..)?;
    records
        .chunks_exact(12)
        .filter_map(|record| {
            // Windows Unicode 的语言标识明确区分简繁；不使用字面全名或 PostScript 名。
            if word(record, 0)? != 3 || !matches!(word(record, 2)?, 1 | 10) {
                return None;
            }
            let region = match word(record, 4)? {
                0x0804 | 0x1004 => 0,
                0x0404 | 0x0c04 | 0x1404 => 1,
                _ => return None,
            };
            let kind = match word(record, 6)? {
                16 => 0,
                1 => 1,
                _ => return None,
            };
            let length = word(record, 8)?;
            let offset = word(record, 10)?;
            if length == 0 || length > 256 || length % 2 != 0 {
                return None;
            }
            let units = strings
                .get(offset..offset + length)?
                .chunks_exact(2)
                .map(|pair| u16::from_be_bytes([pair[0], pair[1]]));
            let name: String = char::decode_utf16(units).collect::<Result<_, _>>().ok()?;
            let name = name.trim();
            (super::is_bounded_text(name, 128)
                && name
                    .chars()
                    .any(|ch| matches!(ch, '\u{3400}'..='\u{9fff}' | '\u{20000}'..='\u{323af}')))
            .then(|| ((region, kind), name.to_owned()))
        })
        .min_by_key(|(priority, _)| *priority)
        .map(|(_, name)| name)
}

#[cfg(test)]
mod tests {
    use super::family;

    fn table(entries: &[(u16, u16, &str)]) -> Vec<u8> {
        let mut header = vec![0, entries.len() as u16, (6 + 12 * entries.len()) as u16];
        let mut strings = Vec::<u16>::new();
        for &(language, kind, name) in entries {
            let text: Vec<_> = name.encode_utf16().collect();
            header.extend([
                3,
                1,
                language,
                kind,
                (text.len() * 2) as u16,
                (strings.len() * 2) as u16,
            ]);
            strings.extend(text);
        }
        header
            .into_iter()
            .chain(strings)
            .flat_map(u16::to_be_bytes)
            .collect()
    }

    #[test]
    fn prefers_simplified_typographic_family() {
        let data = table(&[
            (0x0404, 16, "範例"),
            (0x0804, 1, "示例粗体"),
            (0x0804, 16, "示例"),
        ]);
        assert_eq!(family(&data).as_deref(), Some("示例"));
        assert_eq!(
            family(&table(&[(0x0404, 1, "範例")])).as_deref(),
            Some("範例")
        );
    }

    #[test]
    fn ignores_invalid_or_unrelated_records() {
        let data = table(&[(0x0804, 1, "示例")]);
        for end in 0..data.len() {
            assert_eq!(family(&data[..end]), None);
        }
        assert_eq!(
            family(&table(&[
                (0x0804, 4, "示例粗体"),
                (0x0411, 1, "示例"),
                (0x0804, 1, "示\0例"),
                (0x0804, 1, &"示".repeat(43))
            ])),
            None
        );
    }
}
