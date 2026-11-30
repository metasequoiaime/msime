//! 既有流式协议的增量分帧；只处理字节、换行、BOM 和上限，不解释事件正文或执行 I/O。

#[derive(Debug, Clone, Copy, Eq, PartialEq)]
pub struct SseLimitExceeded;

pub struct SseDecoder {
    line: Vec<u8>,
    skip_lf: bool,
    started: bool,
    data: Vec<u8>,
    has_data: bool,
    received: usize,
    max_line: usize,
    max_data: usize,
    max_total: usize,
}

impl SseDecoder {
    pub fn new(max_line: usize, max_data: usize, max_total: usize) -> Self {
        Self {
            line: Vec::new(),
            skip_lf: false,
            started: false,
            data: Vec::new(),
            has_data: false,
            received: 0,
            max_line,
            max_data,
            max_total,
        }
    }

    /// 先计入本块全部字节，再按需迭代事件；消费者停止迭代时，本块剩余字节直接忽略，与既有完成标记的行为相同。
    pub fn feed<'a>(&'a mut self, bytes: &'a [u8]) -> Result<SseFrames<'a>, SseLimitExceeded> {
        self.received = self.received.saturating_add(bytes.len());
        if self.received > self.max_total {
            return Err(SseLimitExceeded);
        }
        Ok(SseFrames {
            decoder: self,
            bytes,
            offset: 0,
            failed: false,
        })
    }

    fn end_line(&mut self) -> Result<Option<Vec<u8>>, SseLimitExceeded> {
        let mut line = std::mem::take(&mut self.line);
        let mut value = line.as_slice();
        if !self.started {
            self.started = true;
            value = value.strip_prefix(b"\xEF\xBB\xBF").unwrap_or(value);
        }
        let result = if value.is_empty() {
            if std::mem::take(&mut self.has_data) {
                Ok(Some(std::mem::take(&mut self.data)))
            } else {
                Ok(None)
            }
        } else if let Some(data) = value.strip_prefix(b"data:") {
            let data = data.strip_prefix(b" ").unwrap_or(data);
            let separator = usize::from(self.has_data);
            if self.data.len() + separator + data.len() > self.max_data {
                Err(SseLimitExceeded)
            } else {
                if self.has_data {
                    self.data.push(b'\n');
                }
                self.data.extend_from_slice(data);
                self.has_data = true;
                Ok(None)
            }
        } else {
            Ok(None)
        };
        line.clear();
        self.line = line;
        result
    }
}

pub struct SseFrames<'a> {
    decoder: &'a mut SseDecoder,
    bytes: &'a [u8],
    offset: usize,
    failed: bool,
}

impl Iterator for SseFrames<'_> {
    type Item = Result<Vec<u8>, SseLimitExceeded>;

    fn next(&mut self) -> Option<Self::Item> {
        if self.failed {
            return None;
        }
        while let Some(&byte) = self.bytes.get(self.offset) {
            self.offset += 1;
            if std::mem::take(&mut self.decoder.skip_lf) && byte == b'\n' {
                continue;
            }
            if byte == b'\r' || byte == b'\n' {
                self.decoder.skip_lf = byte == b'\r';
                match self.decoder.end_line() {
                    Ok(Some(event)) => return Some(Ok(event)),
                    Ok(None) => {}
                    Err(error) => {
                        self.failed = true;
                        return Some(Err(error));
                    }
                }
            } else {
                if self.decoder.line.len() >= self.decoder.max_line {
                    self.failed = true;
                    return Some(Err(SseLimitExceeded));
                }
                self.decoder.line.push(byte);
            }
        }
        None
    }
}

#[cfg(test)]
#[path = "sse_tests.rs"]
mod tests;
