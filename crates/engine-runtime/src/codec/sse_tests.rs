use super::*;

fn collect(
    chunks: &[&[u8]],
    line: usize,
    data: usize,
    total: usize,
) -> Result<Vec<Vec<u8>>, SseLimitExceeded> {
    let mut decoder = SseDecoder::new(line, data, total);
    let mut events = Vec::new();
    for chunk in chunks {
        events.extend(decoder.feed(chunk)?.collect::<Result<Vec<_>, _>>()?);
    }
    Ok(events)
}

#[test]
fn existing_framing_is_independent_of_chunk_boundaries() {
    let bytes = b"\xEF\xBB\xBF: heartbeat\r\n\r\ndata\rdata: first\r\ndata: second\n\ndata:\r\rdata: \xff\n\nevent: ignored\n\ndata: unfinished";
    let expected = vec![b"first\nsecond".to_vec(), Vec::new(), vec![0xff]];
    assert_eq!(collect(&[bytes], 1024, 1024, 4096).unwrap(), expected);
    let chunks: Vec<_> = bytes.chunks(1).collect();
    assert_eq!(collect(&chunks, 1024, 1024, 4096).unwrap(), expected);
}

#[test]
fn consumer_can_stop_before_later_errors_but_total_is_checked_first() {
    let bytes = b"data: done\n\nxxxxxxxxxxxxxxxx";
    let mut decoder = SseDecoder::new(10, 10, bytes.len());
    {
        let mut frames = decoder.feed(bytes).unwrap();
        assert_eq!(frames.next(), Some(Ok(b"done".to_vec())));
    }
    assert!(decoder.feed(b"x").is_err());

    let mut decoder = SseDecoder::new(10, 10, bytes.len() - 1);
    assert!(decoder.feed(bytes).is_err());
}

#[test]
fn limits_preserve_preceding_events_and_do_not_dispatch_eof() {
    let mut decoder = SseDecoder::new(10, 10, 100);
    let events: Vec<_> = decoder.feed(b"data: ok\n\nxxxxxxxxxxx").unwrap().collect();
    assert_eq!(events, vec![Ok(b"ok".to_vec()), Err(SseLimitExceeded)]);
    assert!(collect(&[b"data: value\n"], 20, 10, 100)
        .unwrap()
        .is_empty());
    assert!(collect(&[b"data: 12345\ndata: 67890\n\n"], 20, 10, 100).is_err());
    assert_eq!(
        collect(&[b"data: 12345\ndata: 6789\n\n"], 20, 10, 100).unwrap(),
        vec![b"12345\n6789".to_vec()]
    );
}
