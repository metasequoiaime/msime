import XCTest

/// Cloud and AI candidates: the session builds the request and judges the reply, the keyboard only carries bytes. Cloud candidates are opt-in on iOS whatever the shared document says.
@MainActor
final class OnlineCandidateTests: XCTestCase {
  private static let cloudBody = Data(#"["SUCCESS", [["nihao", ["泥壕云"]]]]"#.utf8)
  private var state: URL!
  private var storedPreference: Any?

  override func setUp() {
    super.setUp()
    state = FileManager.default.temporaryDirectory
      .appendingPathComponent("msime-online-candidates-\(UUID().uuidString)", isDirectory: true)
    // 传输测试需要实际调用替身，不能复用其他测试写入的进程级云候选缓存。
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: state) {
      var provider = $0["cloud_candidate_provider"] as? [String: Any] ?? [:]
      provider["cache_enabled"] = false
      $0["cloud_candidate_provider"] = provider
    })
    storedPreference = CloudCandidatePreference.defaults.object(forKey: CloudCandidatePreference.key)
  }

  override func tearDown() {
    CloudCandidatePreference.defaults.set(storedPreference, forKey: CloudCandidatePreference.key)
    try? FileManager.default.removeItem(at: state)
    super.tearDown()
  }

  func testCustomCloudDescriptorAndProviderIdentity() throws {
    let descriptor: [String: Any] = ["url": "http://127.0.0.1:8764/candidates", "method": "POST",
      "headers": ["Authorization": "Bearer synthetic", "Content-Type": "application/json"],
      "body_utf8": "{\"query\":\"nihao\"}", "timeout_ms": 200, "connect_timeout_ms": 200,
      "max_response_bytes": 262144, "provider_id": "synthetic-provider"]
    let request = try XCTUnwrap(OnlineCandidateProvider.cloudRequest(descriptor))
    XCTAssertEqual(request.urlRequest.httpMethod, "POST")
    XCTAssertEqual(request.urlRequest.value(forHTTPHeaderField: "Authorization"), "Bearer synthetic")
    XCTAssertEqual(request.urlRequest.httpBody, Data("{\"query\":\"nihao\"}".utf8))
    XCTAssertEqual(request.timeout, 0.2)
    XCTAssertTrue(request.allowsLocalHTTP)
    var query: [String: Any] = ["session_id": 1, "cache_key": "nihao", "identity": "0:nihao",
      "cloud_candidates": true, "cloud_eligible": true, "ai_eligible": false,
      "cloud_request": descriptor]
    let before = OnlineCandidateProvider.signature(query)
    var changed = descriptor
    changed["provider_id"] = "another-provider"
    query["cloud_request"] = changed
    XCTAssertNotEqual(before, OnlineCandidateProvider.signature(query))
    changed["timeout_ms"] = 0
    XCTAssertNil(OnlineCandidateProvider.cloudRequest(changed))
  }

  func testACloudReplyJoinsTheCandidates() throws {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    type(bridge, "nihao")
    let document = try XCTUnwrap(bridge.onlineQuery(), "nihao has no online query")
    let query = try XCTUnwrap(try JSONSerialization.jsonObject(with: document) as? [String: Any])
    XCTAssertTrue(OnlineCandidateProvider.requestsCloud(query), "\(query)")
    let url = try XCTUnwrap(MetasequoiaInputSessionBridge.cloudRequestURL(query: document))
    XCTAssertEqual(url.scheme, "https")

    let applied = try bridge.applyCloudResponse(query: document, body: Self.cloudBody)
    XCTAssertEqual(applied["applied"] as? Bool, true)
    XCTAssertTrue(try bridge.snapshot(from: applied).candidates.contains("泥壕云"))
  }

  func testBridgeRejectsMalformedUnsignedIntegers() {
    XCTAssertEqual(MetasequoiaInputSessionBridge.strictUInt64(NSNumber(value: 7)), 7)
    XCTAssertNil(MetasequoiaInputSessionBridge.strictUInt64(NSNumber(value: 7.5)))
    XCTAssertNil(MetasequoiaInputSessionBridge.strictUInt64(NSNumber(value: true)))
    XCTAssertNil(MetasequoiaInputSessionBridge.strictUInt64(NSNumber(value: -1)))
  }

  func testBridgeRejectsMalformedPreferenceUpdateStatus() {
    XCTAssertTrue(try MetasequoiaInputSessionBridge.preferencesUpdateSucceeded(["deferred": false]))
    XCTAssertFalse(try MetasequoiaInputSessionBridge.preferencesUpdateSucceeded(["deferred": true]))
    for invalid: Any in [1, 0, "false", NSNull()] {
      XCTAssertThrowsError(try MetasequoiaInputSessionBridge.preferencesUpdateSucceeded(["deferred": invalid]),
                           "deferred: \(invalid)")
    }
    XCTAssertThrowsError(try MetasequoiaInputSessionBridge.preferencesUpdateSucceeded([:]))
  }

  func testTransportRejectsUnsafeURLComponents() {
    for value in [
      "https://user:password@example.invalid/translate",
      "https://example.invalid/translate#fragment",
      "https:///translate",
    ] {
      XCTAssertFalse(URLSessionOnlineCandidateTransport.validURL(URL(string: value)), value)
    }
    XCTAssertTrue(URLSessionOnlineCandidateTransport.validURL(
      URL(string: "https://example.invalid/translate")))
  }

  func testSnapshotRejectsCandidateRowsWithoutText() throws {
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let malformed: [String: Any] = [
      "view": [
        "candidates": [["code": "ni", "source": 0], ["text": "你", "code": "ni"]],
      ],
    ]
    XCTAssertThrowsError(try bridge.snapshot(from: malformed))
  }

  func testSnapshotRejectsMalformedCandidateNumericFields() {
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    for field in ["source", "fixed_position"] {
      for invalid: Any in [1.5, true, -1, 256, "1", NSNull()] {
        let malformed: [String: Any] = ["view": ["candidates": [["text": "合成", field: invalid]]]]
        XCTAssertThrowsError(try bridge.snapshot(from: malformed), "\(field): \(invalid)")
      }
    }
  }

  func testSnapshotRejectsMalformedPageCountsAndCaretOffsets() {
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    for field in ["page_count", "caret_position"] {
      for invalid: Any in [1.5, true, -1, "1", NSNull(), NSNumber(value: UInt64.max)] {
        let malformed: [String: Any] = ["view": ["editing_text": "ni", field: invalid]]
        XCTAssertThrowsError(try bridge.snapshot(from: malformed), "\(field): \(invalid)")
      }
    }
    XCTAssertThrowsError(try bridge.snapshot(from: ["view": ["editing_text": "ni", "caret_position": 3]]))
  }

  func testSnapshotRejectsMalformedRuntimeBooleans() {
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    for field in ["handled", "answered_by_pinyin_fallback"] {
      for invalid: Any in [1, 0, "true", NSNull()] {
        let document: [String: Any] = field == "handled"
          ? [field: invalid]
          : ["view": [field: invalid]]
        XCTAssertThrowsError(try bridge.snapshot(from: document), "\(field): \(invalid)")
      }
    }
  }

  func testSnapshotPreservesIntegerBoundsAndUTF8CaretOffsets() throws {
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let snapshot = try bridge.snapshot(from: ["view": [
      "candidates": [["text": "合成", "source": 255, "fixed_position": 255]],
      "page_count": Int.max, "editing_text": "việt", "caret_position": "việt".utf8.count,
    ]])
    XCTAssertEqual(snapshot.candidateSources, [255])
    XCTAssertEqual(snapshot.candidateFixedPositions, [255])
    XCTAssertEqual(snapshot.candidatePageCount, Int.max)
    XCTAssertEqual(snapshot.caretPosition, "việt".utf8.count)

    let defaults = try bridge.snapshot(from: ["view": ["candidates": [["text": "合成"]]]])
    XCTAssertEqual(defaults.candidateSources, [-1])
    XCTAssertEqual(defaults.candidateFixedPositions, [0])
    XCTAssertEqual(defaults.candidatePageCount, 0)
    XCTAssertEqual(defaults.caretPosition, 0)
  }

  func testCloudCandidatesStayOffUntilTheSwitchIsOn() async throws {
    CloudCandidatePreference.enabled = false
    // A document synced from a desktop, where cloud candidates are on.
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: state) { $0["cloud_candidates"] = true })
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    type(bridge, "nihao")
    if let document = bridge.onlineQuery() {
      let query = try XCTUnwrap(try JSONSerialization.jsonObject(with: document) as? [String: Any])
      XCTAssertFalse(OnlineCandidateProvider.requestsCloud(query))
      XCTAssertNil(MetasequoiaInputSessionBridge.cloudRequestURL(query: document))
      XCTAssertEqual(try bridge.applyCloudResponse(query: document, body: Self.cloudBody)["applied"] as? Bool, false)
    }

    // Turning the switch on reaches the live session on its next reload, and never rewrites the shared document.
    CloudCandidatePreference.enabled = true
    let reloaded = expectation(description: "reload")
    bridge.reloadSharedPreferences { _ in reloaded.fulfill() }
    await fulfillment(of: [reloaded], timeout: 15)
    type(bridge, "nihao")
    let document = try XCTUnwrap(bridge.onlineQuery())
    let query = try XCTUnwrap(try JSONSerialization.jsonObject(with: document) as? [String: Any])
    XCTAssertTrue(OnlineCandidateProvider.requestsCloud(query))

    CloudCandidatePreference.enabled = false
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: state) { $0["cloud_candidates"] = true })
    let turnedOff = expectation(description: "reload off")
    bridge.reloadSharedPreferences { _ in turnedOff.fulfill() }
    await fulfillment(of: [turnedOff], timeout: 15)
    type(bridge, "nihao")
    let offDocument = bridge.onlineQuery()
    let offQuery = offDocument.flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }
    XCTAssertFalse(offQuery.map(OnlineCandidateProvider.requestsCloud) ?? false)
    XCTAssertEqual(MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state)?["cloud_candidates"] as? Bool, true)
  }

  func testAReplyForAnAbandonedCompositionIsRefused() throws {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    type(bridge, "nihao")
    let document = try XCTUnwrap(bridge.onlineQuery())
    type(bridge, "shijie")
    let applied = try bridge.applyCloudResponse(query: document, body: Self.cloudBody)
    XCTAssertEqual(applied["applied"] as? Bool, false)
    XCTAssertFalse(try bridge.snapshot(from: applied).candidates.contains("泥壕云"))
  }

  func testTheProviderAsksOnceThePauseEndsAndRendersTheReply() throws {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let transport = RecordingTransport(body: Self.cloudBody)
    let provider = OnlineCandidateProvider(session: bridge, transport: transport)
    let rendered = expectation(description: "rendered")
    var candidates: [String] = []
    provider.onApplied = { candidates = $0.candidates; rendered.fulfill() }

    type(bridge, "nihao")
    provider.refresh(allowed: true)
    // The same composition asked about again is not a second request.
    provider.refresh(allowed: true)
    wait(for: [rendered], timeout: 5)
    XCTAssertTrue(candidates.contains("泥壕云"))
    let requests = transport.requests
    XCTAssertEqual(requests.count, 1)
    XCTAssertEqual(requests.first?.urlRequest.httpMethod, "GET")
    XCTAssertEqual(requests.first?.urlRequest.url?.scheme, "https")
    XCTAssertEqual(requests.first?.timeout, 2)
    XCTAssertEqual(requests.first?.maxBytes, 256 * 1024)
  }

  func testAFailedRequestCanBeRetriedForTheSameComposition() throws {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let transport = FlakyTransport(body: Self.cloudBody)
    let provider = OnlineCandidateProvider(session: bridge, transport: transport)

    type(bridge, "nihao")
    let firstCall = expectation(description: "first request")
    transport.onCall = { if $0 == 1 { firstCall.fulfill() } }
    provider.refresh(allowed: true)
    wait(for: [firstCall], timeout: 5)
    RunLoop.main.run(until: Date().addingTimeInterval(0.1))
    XCTAssertEqual(transport.callCount, 1)

    let rendered = expectation(description: "rendered after retry")
    provider.onApplied = { _ in rendered.fulfill() }
    provider.refresh(allowed: true)
    wait(for: [rendered], timeout: 5)
    XCTAssertEqual(transport.callCount, 2)
    provider.cancel()
  }

  /// 手指按着候选时云候选先不进列表，松手后补上：候选格按位置取词，中途插进一行会选到另一个词。
  func testACloudReplyWaitsUntilTheCandidateIsReleased() throws {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let provider = OnlineCandidateProvider(session: bridge, transport: RecordingTransport(body: Self.cloudBody))
    var held = true
    let waiting = expectation(description: "the reply arrived while a candidate was held")
    waiting.assertForOverFulfill = false
    provider.candidateHeld = {
      if held { waiting.fulfill() }
      return held
    }
    var applied: [MetasequoiaInputSnapshot] = []
    let rendered = expectation(description: "rendered after the release")
    provider.onApplied = {
      applied.append($0)
      rendered.fulfill()
    }

    type(bridge, "nihao")
    provider.refresh(allowed: true)
    wait(for: [waiting], timeout: 5)
    RunLoop.main.run(until: Date().addingTimeInterval(0.1))
    XCTAssertTrue(applied.isEmpty, "a held candidate must keep its place")

    held = false
    wait(for: [rendered], timeout: 5)
    XCTAssertTrue(try XCTUnwrap(applied.first).candidates.contains("泥壕云"))
    provider.cancel()
  }

  /// 松手选了词（或又打了字）以后，等着的那份回答作废。
  func testAReplyHeldBackByAPressIsDroppedOnceTheRequestIsCancelled() {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let provider = OnlineCandidateProvider(session: bridge, transport: RecordingTransport(body: Self.cloudBody))
    var held = true
    let waiting = expectation(description: "the reply arrived while a candidate was held")
    waiting.assertForOverFulfill = false
    provider.candidateHeld = {
      if held { waiting.fulfill() }
      return held
    }
    provider.onApplied = { _ in XCTFail("a cancelled reply must not be applied") }

    type(bridge, "nihao")
    provider.refresh(allowed: true)
    wait(for: [waiting], timeout: 5)
    provider.cancel()
    held = false
    RunLoop.main.run(until: Date().addingTimeInterval(0.2))
  }

  func testNothingIsAskedWithoutTheHostsPermission() {
    CloudCandidatePreference.enabled = true
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    let transport = RecordingTransport(body: Self.cloudBody)
    let provider = OnlineCandidateProvider(session: bridge, transport: transport)
    provider.onApplied = { _ in XCTFail("nothing should be applied") }
    type(bridge, "nihao")
    provider.refresh(allowed: false)
    RunLoop.main.run(until: Date().addingTimeInterval(OnlineCandidateProvider.quietInterval + 0.3))
    XCTAssertTrue(transport.requests.isEmpty)
  }

  func testTheAIDescriptorMustBeAnHTTPSPost() {
    let descriptor: [String: Any] = [
      "url": "https://example.invalid/v1/chat/completions", "method": "POST",
      "headers": ["Authorization": "Bearer secret", "Content-Type": "application/json"],
      "body": ["model": "m"], "timeout_ms": 8000, "connect_timeout_ms": 2500, "max_response_bytes": 1_048_576,
    ]
    let request = OnlineCandidateProvider.aiRequest(descriptor)
    XCTAssertEqual(request?.urlRequest.httpMethod, "POST")
    XCTAssertEqual(request?.urlRequest.value(forHTTPHeaderField: "Authorization"), "Bearer secret")
    XCTAssertEqual(request?.timeout, 8)
    XCTAssertEqual(request?.connectTimeout, 2.5)
    XCTAssertEqual(request?.maxBytes, 1_048_576)

    var plain = descriptor
    plain["url"] = "http://example.invalid/v1/chat/completions"
    XCTAssertNil(OnlineCandidateProvider.aiRequest(plain))
    // 局域网里的本地模型服务（如 LM Studio）可以用 http，传输层也要放行它。
    var local = descriptor
    local["url"] = "http://192.168.1.20:1234/v1/chat/completions"
    let localRequest = OnlineCandidateProvider.aiRequest(local)
    XCTAssertEqual(localRequest?.urlRequest.url?.absoluteString, "http://192.168.1.20:1234/v1/chat/completions")
    XCTAssertEqual(localRequest?.allowsLocalHTTP, true)
    XCTAssertTrue(URLSessionOnlineCandidateTransport.validURL(localRequest?.urlRequest.url, allowsLocalHTTP: true))
    XCTAssertFalse(URLSessionOnlineCandidateTransport.validURL(localRequest?.urlRequest.url))
    XCTAssertFalse(URLSessionOnlineCandidateTransport.validURL(URL(string: "http://8.8.8.8/v1"), allowsLocalHTTP: true))
    var get = descriptor
    get["method"] = "GET"
    XCTAssertNil(OnlineCandidateProvider.aiRequest(get))
  }

  func testTheAIDescriptorRejectsCredentialsFragmentsAndMissingHosts() {
    let descriptor: [String: Any] = [
      "url": "https://example.invalid/v1/chat/completions", "method": "POST",
      "body": ["model": "m"],
    ]
    for url in [
      "https://user:password@example.invalid/v1/chat/completions",
      "https://example.invalid/v1/chat/completions#fragment",
      "https:///v1/chat/completions",
    ] {
      var malformed = descriptor
      malformed["url"] = url
      XCTAssertNil(OnlineCandidateProvider.aiRequest(malformed), "must reject \(url)")
    }
  }

  func testAIDescriptorRejectsMalformedNumericFields() {
    let descriptor: [String: Any] = [
      "url": "https://example.invalid/v1/chat/completions", "method": "POST",
      "body": ["model": "m"], "timeout_ms": 8000, "connect_timeout_ms": 2500,
      "max_response_bytes": 1_048_576,
    ]
    var fractional = descriptor
    fractional["timeout_ms"] = 8000.5
    XCTAssertNil(OnlineCandidateProvider.aiRequest(fractional))
    var boolean = descriptor
    boolean["max_response_bytes"] = true
    XCTAssertNil(OnlineCandidateProvider.aiRequest(boolean))
    var negative = descriptor
    negative["connect_timeout_ms"] = -1
    XCTAssertNil(OnlineCandidateProvider.aiRequest(negative))

    XCTAssertNil(OnlineCandidateProvider.aiCandidateLimit([
      "ai_eligible": true, "ai_assistant": ["enabled": true, "candidate_limit": 1.5],
    ]))
    XCTAssertNil(OnlineCandidateProvider.aiCandidateLimit([
      "ai_eligible": true, "ai_assistant": ["enabled": true, "candidate_limit": true],
    ]))
  }

  func testTheAIDescriptorDefaultsAbsentTransportLimits() {
    let descriptor: [String: Any] = [
      "url": "https://example.invalid/v1/chat/completions", "method": "POST",
      "body": ["model": "m"],
    ]
    let request = OnlineCandidateProvider.aiRequest(descriptor)
    XCTAssertEqual(request?.timeout, 8)
    XCTAssertEqual(request?.connectTimeout, 2.5)
    XCTAssertEqual(request?.maxBytes, 1_048_576)
    XCTAssertNil(OnlineCandidateProvider.aiCandidateLimit(["ai_assistant": ["candidate_limit": true]]))
    XCTAssertNil(OnlineCandidateProvider.aiCandidateLimit(["ai_assistant": ["candidate_limit": 2.5]]))
  }

  func testTheSignatureIgnoresTheGenerationButNotTheAssistant() {
    let query: [String: Any] = [
      "session_id": 1, "generation": 3, "cache_key": "nihao", "identity": "q", "cloud_candidates": true,
      "ai_assistant": ["enabled": true, "model": "a"],
    ]
    var advanced = query
    advanced["generation"] = 4
    XCTAssertEqual(OnlineCandidateProvider.signature(query), OnlineCandidateProvider.signature(advanced))
    var otherModel = query
    otherModel["ai_assistant"] = ["enabled": true, "model": "b"]
    XCTAssertNotEqual(OnlineCandidateProvider.signature(query), OnlineCandidateProvider.signature(otherModel))
    var splitCache = query
    splitCache["cache_key"] = "a:b"
    splitCache["identity"] = "c"
    var splitIdentity = query
    splitIdentity["cache_key"] = "a"
    splitIdentity["identity"] = "b:c"
    XCTAssertNotEqual(OnlineCandidateProvider.signature(splitCache), OnlineCandidateProvider.signature(splitIdentity))
  }

  func testTheSignatureTracksProviderEligibility() {
    let query: [String: Any] = [
      "session_id": 1, "cache_key": "nihao", "identity": "q", "cloud_candidates": true,
      "cloud_eligible": true, "ai_eligible": true,
      "ai_assistant": ["enabled": true, "model": "a"],
    ]
    var cloudIneligible = query
    cloudIneligible["cloud_eligible"] = false
    XCTAssertNotEqual(OnlineCandidateProvider.signature(query), OnlineCandidateProvider.signature(cloudIneligible))

    var aiIneligible = query
    aiIneligible["ai_eligible"] = false
    XCTAssertNotEqual(OnlineCandidateProvider.signature(query), OnlineCandidateProvider.signature(aiIneligible))
  }

  /// 只有云候选失败才重试；AI 没有结果时同一组字不再问（#6888）。
  func testOnlyACloudFailureIsRetried() {
    XCTAssertTrue(OnlineCandidateProvider.shouldRetryAfterFetch(cloudRequested: true, cloudApplied: false))
    XCTAssertFalse(OnlineCandidateProvider.shouldRetryAfterFetch(cloudRequested: true, cloudApplied: true))
    XCTAssertFalse(OnlineCandidateProvider.shouldRetryAfterFetch(cloudRequested: false, cloudApplied: false))
  }

  /// AI 回答为空：共享内核不再在回答前放占位行，空回答也不改候选列表（resolve 答 applied:false），之后同一组字的重画不再向 AI 发请求，组字变了才再问（#6888）。
  func testAnEmptyAIAnswerChangesNothingAndIsNotAskedAgain() throws {
    CloudCandidatePreference.enabled = false
    _ = MetasequoiaInputSessionBridge(stateRoot: state)
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: state) {
      $0["ai_assistant"] = ["enabled": true, "provider": "custom", "model": "synthetic-model",
                            "endpoint": "https://ai.example.invalid/v1/chat/completions", "candidate_limit": 1]
    })
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    XCTAssertTrue(bridge.setAICredential("synthetic-token"))
    let transport = CountingTransport(body: Data(#"{"choices":[{"message":{"content":"{\"candidates\":[]}"}}]}"#.utf8))
    let provider = OnlineCandidateProvider(session: bridge, transport: transport)
    let allTexts = { () throws -> [String] in
      let rows = try XCTUnwrap(bridge.allCandidates()["candidates"] as? [[String: Any]])
      return rows.compactMap { $0["text"] as? String }
    }
    // 等空回答真的处理完：provider 记下了这次请求的签名（换了组字时是一个新签名），而不是等一段固定时间。
    let resolved = { (previous: String?) -> String? in
      let deadline = Date().addingTimeInterval(5)
      while provider.aiResolvedSignature == nil || provider.aiResolvedSignature == previous, Date() < deadline {
        RunLoop.main.run(until: Date().addingTimeInterval(0.05))
      }
      return provider.aiResolvedSignature
    }

    _ = bridge.cancel()
    var typed: MetasequoiaInputSnapshot?
    for letter in "nihao" { typed = bridge.handleCharacter(String(letter)) }
    let waiting = try XCTUnwrap(typed)
    XCTAssertFalse(waiting.candidateSources.contains(CandidateMarker.aiPendingSource),
                   "no AI placeholder before the answer: \(waiting.candidates)")
    XCTAssertFalse(waiting.candidates.contains("…"))
    let before = try allTexts()
    var applied = 0
    provider.onApplied = { _ in applied += 1 }
    provider.refresh(allowed: true)
    let first = try XCTUnwrap(resolved(nil), "the empty AI answer was never handled")
    XCTAssertEqual(transport.callCount, 1)
    XCTAssertEqual(applied, 0, "an empty answer renders nothing")
    XCTAssertEqual(try allTexts(), before)
    let document = try XCTUnwrap(bridge.onlineQuery())
    XCTAssertEqual(try bridge.resolveOnlineCandidates(query: document, source: 1)["applied"] as? Bool, false)
    XCTAssertEqual(try allTexts(), before)

    // 键盘之后的每次重画都会调 refresh：同一组字不再发请求。
    for _ in 0..<3 {
      provider.refresh(allowed: true)
      RunLoop.main.run(until: Date().addingTimeInterval(OnlineCandidateProvider.quietInterval + 0.2))
    }
    XCTAssertEqual(transport.callCount, 1)

    type(bridge, "zhongguo")
    provider.refresh(allowed: true)
    let second = try XCTUnwrap(resolved(first), "the new composition's empty AI answer was never handled")
    XCTAssertNotEqual(second, first)
    XCTAssertEqual(transport.callCount, 2)
    XCTAssertEqual(applied, 0)
    provider.cancel()
  }

  private func type(_ bridge: MetasequoiaInputSessionBridge, _ letters: String) {
    _ = bridge.cancel()
    for letter in letters { _ = bridge.handleCharacter(String(letter)) }
  }
}

private final class RecordingTransport: OnlineCandidateTransport, @unchecked Sendable {
  private let body: Data
  private let lock = NSLock()
  private var recorded: [OnlineCandidateRequest] = []

  init(body: Data) { self.body = body }

  var requests: [OnlineCandidateRequest] { lock.withLock { recorded } }

  func fetch(_ request: OnlineCandidateRequest) async -> Data? {
    lock.withLock { recorded.append(request) }
    return body
  }
}

private final class CountingTransport: OnlineCandidateTransport, @unchecked Sendable {
  private let body: Data
  private let lock = NSLock()
  private var calls = 0

  init(body: Data) { self.body = body }

  var callCount: Int { lock.withLock { calls } }

  func fetch(_ request: OnlineCandidateRequest) async -> Data? {
    lock.withLock { calls += 1 }
    return body
  }
}

private final class FlakyTransport: OnlineCandidateTransport, @unchecked Sendable {
  private let body: Data
  private let lock = NSLock()
  private var calls = 0
  var onCall: ((Int) -> Void)?

  init(body: Data) { self.body = body }

  var callCount: Int { lock.withLock { calls } }

  func fetch(_ request: OnlineCandidateRequest) async -> Data? {
    let call = lock.withLock {
      calls += 1
      return calls
    }
    if call == 1 {
      // 在提供器处理完失败返回后再通知测试，避免把仍在执行的请求误当成已结束。
      DispatchQueue.main.async { [weak self] in self?.onCall?(call) }
    } else {
      onCall?(call)
    }
    return call == 1 ? nil : body
  }
}
